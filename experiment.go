package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Quality runs: the user's own questions, each sent on its own, graded by a
// plain rule and stored with the conditions they were made under. There is no
// overall score or ranking.
const (
	evalSetsFile   = "config/evalsets.json"
	experimentFile = "config/experiments.json"
	maxExperiments = 100
	maxItems       = 50
)

type evalItem struct {
	Question string `json:"question"`
	Expected string `json:"expected"`
	Kind     string `json:"kind"` // number, exact, contains or free
}

type evalSet struct {
	Name  string     `json:"name"`
	Items []evalItem `json:"items"`
}

type evalAnswer struct {
	Item    int    `json:"item"`
	Run     int    `json:"run"`
	Text    string `json:"text"`
	Verdict string `json:"verdict"` // correct, wrong, format, failed or free
	// Whether the reply was only the answer. Unset when the kind has no form.
	Format *bool  `json:"format,omitempty"`
	Prefer string `json:"prefer,omitempty"` // the user's opinion of a free answer
}

type experiment struct {
	ID           string       `json:"id"`
	When         string       `json:"when"`
	Host         string       `json:"host"`
	HostName     string       `json:"hostName"`
	Model        string       `json:"model"`
	ModelBytes   int64        `json:"modelBytes"`
	ModelSHA256  string       `json:"modelSha256"`
	Quant        string       `json:"quant"`
	Engine       string       `json:"engine"`
	Device       string       `json:"device"`
	Context      int          `json:"context"`
	Temperature  float64      `json:"temperature"`
	Runs         int          `json:"runs"`
	SetName      string       `json:"setName"`
	SetVersion   string       `json:"setVersion"`
	Items        []evalItem   `json:"items"`
	LoadSeconds  float64      `json:"loadSeconds"`
	FirstTokenMs float64      `json:"firstTokenMs"`
	OutputSpeed  float64      `json:"outputPerSecond"`
	VRAMMiB      int          `json:"vramMiB,omitempty"`
	Answers      []evalAnswer `json:"answers"`
	Imported     bool         `json:"imported,omitempty"`
	Error        string       `json:"error,omitempty"`
}

var numberPattern = regexp.MustCompile(`-?\d+(?:,\d{3})*(?:\.\d+)?`)

// plain drops what does not change an answer: case, space and closing marks.
func plain(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(".!?。\"'`*", r) })
}

// grade judges the value and, apart from it, whether the reply kept to the form.
func grade(item evalItem, reply string) (string, *bool) {
	got, want := plain(reply), plain(item.Expected)
	yes, no := true, false
	verdict := func(ok bool) string {
		if ok {
			return "correct"
		}
		return "wrong"
	}
	switch {
	case item.Kind == "free":
		return "free", nil
	case got == "":
		return "format", &no
	case item.Kind == "contains":
		return verdict(strings.Contains(got, want)), nil
	case item.Kind == "number":
		found := numberPattern.FindAllString(got, -1)
		if len(found) == 0 {
			return "format", &no
		}
		// The last number is taken as the answer: sums come before results.
		value := func(s string) float64 {
			v, _ := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
			return v
		}
		last := found[len(found)-1]
		form := &no
		if got == last {
			form = &yes
		}
		return verdict(value(last) == value(want)), form
	}
	if got == want {
		return "correct", &yes
	}
	return verdict(strings.Contains(got, want)), &no
}

func checkItems(items []evalItem) error {
	if len(items) == 0 || len(items) > maxItems {
		return fmt.Errorf("문항은 1~%d개여야 합니다", maxItems)
	}
	for _, i := range items {
		if strings.TrimSpace(i.Question) == "" || len(i.Question) > 8000 || len(i.Expected) > 500 {
			return errors.New("질문이 비었거나 너무 깁니다")
		}
		switch i.Kind {
		case "free":
		case "exact", "contains":
			if plain(i.Expected) == "" {
				return errors.New("정답이 비었습니다")
			}
		case "number":
			if numberPattern.FindString(i.Expected) != plain(i.Expected) || plain(i.Expected) == "" {
				return errors.New("숫자 문항의 정답은 숫자만 적어 주세요")
			}
		default:
			return errors.New("알 수 없는 문항 종류입니다")
		}
	}
	return nil
}

// setVersion changes when any question or answer does.
func setVersion(items []evalItem) string {
	b, _ := json.Marshal(items)
	return fmt.Sprintf("%x", sha256.Sum256(b))[:8]
}

var quantPattern = regexp.MustCompile(`(?i)[-._](i?q\d(?:_[a-z0-9]+)*|b?f(?:16|32))(?:[-.]|\.gguf$)`)

func quantOf(model string) string {
	if m := quantPattern.FindStringSubmatch(model); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

var hashed = map[string]string{}

// modelIdentity hashes the file once for each size and change time.
func modelIdentity(ctx context.Context, name string) (int64, string) {
	f, err := os.Open(filepath.Join("models", name))
	if err != nil {
		return 0, ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, ""
	}
	at := fmt.Sprint(name, info.Size(), info.ModTime().UnixNano())
	if sum := hashed[at]; sum != "" {
		return info.Size(), sum
	}
	sum := sha256.New()
	buffer := make([]byte, 4<<20)
	for ctx.Err() == nil {
		n, err := f.Read(buffer)
		sum.Write(buffer[:n])
		if err == io.EOF {
			hashed[at] = fmt.Sprintf("%x", sum.Sum(nil))
			break
		}
		if err != nil {
			break
		}
	}
	return info.Size(), hashed[at]
}

// Builds write this line differently, so it is kept as the engine says it.
var engineVersionPattern = regexp.MustCompile(`(?m)^version: ([^\r\n]{1,100})`)

func engineVersion(gpu bool) string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	exe := executable(gpu)
	cmd := exec.CommandContext(ctx, exe, "--version")
	cmd.Env = engineEnv(exe)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput()
	if m := engineVersionPattern.FindSubmatch(out); m != nil {
		return "llama.cpp " + string(m[1])
	}
	return ""
}

func evalSets() []evalSet {
	list := []evalSet{}
	if b, err := os.ReadFile(evalSetsFile); err == nil && json.Unmarshal(b, &list) != nil {
		list = []evalSet{}
	}
	return list
}

func experiments() []experiment {
	list := []experiment{}
	if b, err := os.ReadFile(experimentFile); err == nil && json.Unmarshal(b, &list) != nil {
		list = []experiment{}
	}
	return list
}

func saveExperiments(list []experiment) error {
	if len(list) > maxExperiments {
		list = list[len(list)-maxExperiments:]
	}
	return writeJSON(experimentFile, list)
}

type evalRequest struct {
	Model       string
	Context     int
	Temperature float64
	Runs        int
	SetName     string
	Items       []evalItem
}

// ask and load are variables so that tests can run without an engine.
var evalAsk = func(ctx context.Context, question string, temperature float64, tokens int) (benchSample, error) {
	return askEngine(ctx, map[string]any{
		"messages": []map[string]string{{"role": "user", "content": question}}, "stream": true,
		"max_tokens": tokens, "temperature": temperature, "cache_prompt": false,
	})
}
var evalLoad = func(c Config) string { stop(); return start(c) }

// runExperiment owns the engine while it works.
func runExperiment(ctx context.Context, q evalRequest, progress func(done int)) experiment {
	h := thisHost()
	e := experiment{ID: random()[:16], When: time.Now().Format("2006-01-02 15:04"), Host: h.ID, HostName: h.Name,
		Model: q.Model, Quant: quantOf(q.Model), Context: q.Context, Temperature: q.Temperature, Runs: q.Runs,
		SetName: q.SetName, SetVersion: setVersion(q.Items), Items: q.Items, Answers: []evalAnswer{}}
	e.ModelBytes, e.ModelSHA256 = modelIdentity(ctx, q.Model)
	since := time.Now()
	e.Device = evalLoad(Config{Model: q.Model, Context: q.Context, Temperature: q.Temperature})
	e.LoadSeconds = time.Since(since).Seconds()
	if e.Device == "" {
		e.Error = "모델을 불러오지 못했습니다"
		return e
	}
	e.Engine = engineVersion(strings.HasPrefix(e.Device, "GPU"))
	// The first request prepares the engine and is not counted.
	evalAsk(ctx, "Hi", 0, 8)
	first, speed := []float64{}, []float64{}
	for run := range q.Runs {
		for i, item := range q.Items {
			if ctx.Err() != nil {
				return e
			}
			progress(run*len(q.Items) + i)
			question := item.Question
			if strings.Contains(strings.ToLower(q.Model), "qwen3") {
				question += " /no_think"
			}
			s, err := evalAsk(ctx, question, q.Temperature, min(1024, q.Context/2))
			a := evalAnswer{Item: i, Run: run, Text: strings.TrimSpace(s.text)}
			switch {
			case err != nil:
				a.Verdict, a.Text = "failed", err.Error()
			case s.finish == "length":
				// A cut answer is not judged.
				a.Verdict = "failed"
			default:
				a.Verdict, a.Format = grade(item, a.Text)
				first, speed = append(first, s.first), append(speed, s.outputSpeed)
			}
			if r := []rune(a.Text); len(r) > 4000 {
				a.Text = string(r[:4000])
			}
			e.Answers = append(e.Answers, a)
		}
	}
	e.FirstTokenMs, e.OutputSpeed = median(first), median(speed)
	e.VRAMMiB = deviceVRAM(ctx, e.Device)
	return e
}

func startExperiment(q evalRequest) error {
	if !slices.Contains(models(), q.Model) {
		return errors.New("설치된 모델을 고르세요")
	}
	if !valid(Config{Model: q.Model, Context: q.Context, Temperature: q.Temperature}) {
		return errors.New("문맥 길이나 온도가 올바르지 않습니다")
	}
	if q.Runs != 1 && q.Runs != 3 && q.Runs != 5 {
		return errors.New("반복은 1, 3, 5회 중에서 고르세요")
	}
	if err := checkItems(q.Items); err != nil {
		return err
	}
	return ownEngine("eval", q.Model, q.Runs*len(q.Items), func(ctx context.Context) {
		e := runExperiment(ctx, q, benchProgress)
		// A cancelled run is not a result.
		if ctx.Err() != nil {
			return
		}
		lock.Lock()
		defer lock.Unlock()
		if saveExperiments(append(experiments(), e)) != nil {
			event("평가 결과 저장 실패")
		}
		event("품질 평가 · " + q.Model)
	})
}

// importExperiments takes results made elsewhere. They are only shown beside
// this host's own and are never used to configure or run anything.
func importExperiments(list []experiment) (int, error) {
	if len(list) == 0 || len(list) > maxExperiments {
		return 0, errors.New("가져올 결과가 없거나 너무 많습니다")
	}
	have := experiments()
	added := 0
	for _, e := range list {
		if len(e.ID) == 0 || len(e.ID) > 64 || len(e.Model) > 200 || len(e.HostName) > 120 || len(e.Answers) > maxItems*5 || checkItems(e.Items) != nil {
			return 0, errors.New("QOOK 실험 결과 파일이 아닙니다")
		}
		for _, a := range e.Answers {
			if a.Item < 0 || a.Item >= len(e.Items) || len(a.Text) > 16000 {
				return 0, errors.New("QOOK 실험 결과 파일이 아닙니다")
			}
		}
		if slices.ContainsFunc(have, func(h experiment) bool { return h.ID == e.ID }) {
			continue
		}
		e.Imported = true
		have = append(have, e)
		added++
	}
	return added, saveExperiments(have)
}

func evalAPI(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Action      string
		Run         evalRequest
		Set         evalSet
		ID, Value   string
		Answer      int
		Experiments []experiment
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	var err error
	added := 0
	// Changes to the stored files happen one at a time.
	change := func(f func() error) error {
		lock.Lock()
		defer lock.Unlock()
		return f()
	}
	switch q.Action {
	case "status":
	case "run":
		err = startExperiment(q.Run)
	case "cancel":
		cancelBench()
	case "saveSet":
		name := strings.TrimSpace(q.Set.Name)
		if name == "" || len([]rune(name)) > 60 {
			err = errors.New("문제 세트 이름을 적어 주세요")
		} else if err = checkItems(q.Set.Items); err == nil {
			err = change(func() error {
				list := slices.DeleteFunc(evalSets(), func(s evalSet) bool { return s.Name == name })
				if len(list) >= 30 {
					return errors.New("문제 세트는 30개까지 저장합니다")
				}
				return writeJSON(evalSetsFile, append(list, evalSet{name, q.Set.Items}))
			})
		}
	case "deleteSet":
		err = change(func() error {
			return writeJSON(evalSetsFile, slices.DeleteFunc(evalSets(), func(s evalSet) bool { return s.Name == q.Set.Name }))
		})
	case "delete":
		err = change(func() error {
			return saveExperiments(slices.DeleteFunc(experiments(), func(e experiment) bool { return e.ID == q.ID }))
		})
	case "prefer":
		if q.Value != "" && q.Value != "good" && q.Value != "bad" {
			err = errors.New("Unknown value")
			break
		}
		err = change(func() error {
			list := experiments()
			for i := range list {
				if list[i].ID == q.ID && q.Answer >= 0 && q.Answer < len(list[i].Answers) && list[i].Answers[q.Answer].Verdict == "free" {
					list[i].Answers[q.Answer].Prefer = q.Value
					return saveExperiments(list)
				}
			}
			return errors.New("답을 찾지 못했습니다")
		})
	case "import":
		err = change(func() (e error) { added, e = importExperiments(q.Experiments); return })
	default:
		err = errors.New("Unknown action")
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	v := benchStatus("eval")
	v["sets"], v["results"], v["added"], v["host"] = evalSets(), experiments(), added, thisHost().ID
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
