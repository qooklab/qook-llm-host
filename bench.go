package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Benchmark Center: load each chosen model, send the same request a few times
// and keep what the engine reports. There is no score, only measured values.
const (
	measuringState = "측정 중"
	benchRuns      = 3
	benchTokens    = 128
	benchFile      = "config/benchmarks.json"
)

const benchPrompt = `You are reviewing notes about a small program that runs language models on a personal computer.
The program starts an inference engine, keeps one model in memory, and answers questions from a web page.
Loading a model reads several gigabytes from disk and copies its layers to the graphics card when one is present.
When the graphics memory is too small, some or all layers stay in system memory and generation becomes slower.
A conversation is limited by the context size, which counts both the question and the answer in tokens.
Older messages are left out when the conversation no longer fits, while the instructions of the user are kept.
The program can search a folder of source code, propose changes, and run the test command after the user approves it.
It never sends the conversation to another computer, and it works without a network once the model is installed.
A person who wants to choose a model usually asks how long it takes to load, how soon the first word appears,
and how many words it writes each second on this particular machine.
Write a detailed explanation of which of these matters most for interactive use, and why.`

type benchResult struct {
	Model        string  `json:"model"`
	When         string  `json:"when"`
	Device       string  `json:"device"`
	Context      int     `json:"context"`
	LoadSeconds  float64 `json:"loadSeconds"`
	FirstTokenMs float64 `json:"firstTokenMs"`
	PromptTokens int     `json:"promptTokens"`
	PromptSpeed  float64 `json:"promptPerSecond"`
	OutputTokens int     `json:"outputTokens"`
	OutputSpeed  float64 `json:"outputPerSecond"`
	VRAMMiB      int     `json:"vramMiB,omitempty"` // the whole device, not only the model
	Runs         int     `json:"runs"`
	Error        string  `json:"error,omitempty"`
}

var bench struct {
	sync.Mutex
	kind   string // speed or eval
	step   string
	done   int
	total  int
	cancel context.CancelFunc
}

// measuring turns off speculative decoding, which would speed up repeated text.
var measuring atomic.Bool

func benchHistory() []benchResult {
	list := []benchResult{}
	if b, err := os.ReadFile(benchFile); err == nil && json.Unmarshal(b, &list) != nil {
		list = []benchResult{}
	}
	return list
}

func saveBench(r benchResult) error {
	list := append(benchHistory(), r)
	if len(list) > 200 {
		list = list[len(list)-200:]
	}
	b, err := json.MarshalIndent(list, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(benchFile+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(benchFile+".tmp", benchFile)
}

type benchSample struct {
	first        float64
	promptTokens int
	promptSpeed  float64
	outputTokens int
	outputSpeed  float64
	text, finish string
}

// sampler reads one streamed answer and the timings the engine adds to it.
type sampler struct {
	benchSample
	since time.Time
}

func (s *sampler) line(text string) {
	data, ok := strings.CutPrefix(text, "data: ")
	if !ok || data == "[DONE]" {
		return
	}
	var chunk struct {
		Choices []struct {
			Delta struct {
				Content   string `json:"content"`
				Reasoning string `json:"reasoning_content"`
			} `json:"delta"`
			Finish string `json:"finish_reason"`
		} `json:"choices"`
		Timings *struct {
			PromptN     int     `json:"prompt_n"`
			PromptSpeed float64 `json:"prompt_per_second"`
			OutputN     int     `json:"predicted_n"`
			OutputSpeed float64 `json:"predicted_per_second"`
		} `json:"timings"`
	}
	if json.Unmarshal([]byte(data), &chunk) != nil {
		return
	}
	if s.first == 0 && len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content+chunk.Choices[0].Delta.Reasoning != "" {
		s.first = float64(time.Since(s.since).Microseconds()) / 1000
	}
	if len(chunk.Choices) > 0 {
		s.text += chunk.Choices[0].Delta.Content
		if f := chunk.Choices[0].Finish; f != "" {
			s.finish = f
		}
	}
	if t := chunk.Timings; t != nil {
		s.promptTokens, s.promptSpeed, s.outputTokens, s.outputSpeed = t.PromptN, t.PromptSpeed, t.OutputN, t.OutputSpeed
	}
}

func readSample(stream io.Reader, since time.Time) (benchSample, error) {
	s := sampler{since: since}
	lines := bufio.NewScanner(stream)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		s.line(lines.Text())
	}
	if err := lines.Err(); err != nil {
		return s.benchSample, err
	}
	if s.outputTokens == 0 || s.first == 0 {
		return s.benchSample, errors.New("측정 불가 · 엔진이 시간을 알려 주지 않았습니다")
	}
	return s.benchSample, nil
}

func askOnce(ctx context.Context, tokens int) (benchSample, error) {
	return askEngine(ctx, map[string]any{
		"messages": []map[string]string{{"role": "user", "content": benchPrompt}}, "stream": true,
		"max_tokens": tokens, "temperature": 0, "cache_prompt": false, "ignore_eos": true,
	})
}

func askEngine(ctx context.Context, body map[string]any) (benchSample, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint+"/v1/chat/completions", bytes.NewReader(b))
	if err != nil {
		return benchSample{}, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	since := time.Now()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return benchSample{}, errors.New("측정 요청이 실패했습니다")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return benchSample{}, errors.New("엔진이 요청을 처리하지 못했습니다")
	}
	return readSample(res.Body, since)
}

func median(values []float64) float64 {
	v := slices.Clone(values)
	slices.Sort(v)
	if len(v) == 0 {
		return 0
	}
	return (v[(len(v)-1)/2] + v[len(v)/2]) / 2
}

func summarize(samples []benchSample) (r benchResult) {
	pick := func(f func(benchSample) float64) float64 {
		v := []float64{}
		for _, s := range samples {
			v = append(v, f(s))
		}
		return median(v)
	}
	r.Runs = len(samples)
	r.FirstTokenMs = pick(func(s benchSample) float64 { return s.first })
	r.PromptSpeed = pick(func(s benchSample) float64 { return s.promptSpeed })
	r.OutputSpeed = pick(func(s benchSample) float64 { return s.outputSpeed })
	if len(samples) > 0 {
		r.PromptTokens, r.OutputTokens = samples[0].promptTokens, samples[0].outputTokens
	}
	return r
}

// measure owns the engine. The state keeps every other user of it away.
func measure(ctx context.Context, name string, c Config) benchResult {
	r := benchResult{Model: name, When: time.Now().Format("2006-01-02 15:04"), Context: c.Context}
	c.Model = name
	stop()
	since := time.Now()
	r.Device = start(c)
	r.LoadSeconds = time.Since(since).Seconds()
	if r.Device == "" {
		r.Error = "모델을 불러오지 못했습니다"
		return r
	}
	samples := []benchSample{}
	// The first request prepares the engine and is not counted.
	_, err := askOnce(ctx, 8)
	for len(samples) < benchRuns && err == nil {
		var s benchSample
		if s, err = askOnce(ctx, benchTokens); err == nil {
			samples = append(samples, s)
		}
	}
	if err != nil {
		r.Error = err.Error()
		return r
	}
	sum := summarize(samples)
	sum.Model, sum.When, sum.Context, sum.Device, sum.LoadSeconds = r.Model, r.When, r.Context, r.Device, r.LoadSeconds
	sum.VRAMMiB = deviceVRAM(ctx, r.Device)
	return sum
}

// deviceVRAM is the whole device's use, read after the work that filled it.
func deviceVRAM(ctx context.Context, device string) int {
	if !strings.HasPrefix(device, "GPU") {
		return 0
	}
	// The reading is taken every 1.5 seconds, so wait for one from now.
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}
	if g := gpuReading.Load(); g != nil {
		return g.Used
	}
	return 0
}

// ownEngine runs work that loads models itself and puts back what was there,
// whether it finishes, fails or is cancelled.
func ownEngine(kind, step string, total int, work func(context.Context)) error {
	lock.Lock()
	defer lock.Unlock()
	if state == "로딩" || state == "생성 중" || state == measuringState {
		return errors.New("지금은 측정할 수 없습니다. 하던 작업이 끝난 뒤 다시 누르세요")
	}
	before, beforeState := cfg, state
	ctx, cancel := context.WithCancel(context.Background())
	bench.Lock()
	bench.kind, bench.step, bench.done, bench.total, bench.cancel = kind, step, 0, total, cancel
	bench.Unlock()
	state = measuringState
	measuring.Store(true)
	event("측정 시작")
	go func() {
		defer cancel()
		work(ctx)
		measuring.Store(false)
		stop()
		// The model that was there before comes back.
		actual := ""
		if beforeState == "준비" {
			actual = restart(before)
		}
		lock.Lock()
		defer lock.Unlock()
		switch {
		case beforeState != "준비":
			state = beforeState
		case actual == "":
			state = "오류"
			event("측정 뒤 모델을 다시 불러오지 못함")
		default:
			state, device, lastUsed = "준비", actual, time.Now()
		}
		bench.Lock()
		bench.step, bench.cancel = "", nil
		bench.Unlock()
		event("측정 끝")
	}()
	return nil
}

var restart = start

func benchProgress(done int) {
	bench.Lock()
	defer bench.Unlock()
	bench.done = done
}

func startBench(names []string) error {
	installed := models()
	chosen := []string{}
	for _, n := range names {
		if slices.Contains(installed, n) && !slices.Contains(chosen, n) {
			chosen = append(chosen, n)
		}
	}
	if len(chosen) == 0 {
		return errors.New("측정할 모델을 고르세요")
	}
	lock.Lock()
	before := cfg
	lock.Unlock()
	return ownEngine("speed", chosen[0], len(chosen), func(ctx context.Context) {
		for i, name := range chosen {
			if ctx.Err() != nil {
				break
			}
			bench.Lock()
			bench.step, bench.done = name, i
			bench.Unlock()
			r := measure(ctx, name, before)
			// A cancelled run is not a result.
			if ctx.Err() != nil {
				break
			}
			err := saveBench(r)
			lock.Lock()
			if err != nil {
				event("측정 결과 저장 실패")
			}
			event("측정 · " + name)
			lock.Unlock()
		}
	})
}

// benchStatus reports progress to the screen that started this kind of work.
func benchStatus(kind string) map[string]any {
	bench.Lock()
	defer bench.Unlock()
	return map[string]any{"running": bench.step != "" && bench.kind == kind, "step": bench.step, "done": bench.done, "total": bench.total}
}

func cancelBench() {
	bench.Lock()
	defer bench.Unlock()
	if bench.cancel != nil {
		bench.cancel()
	}
}

func benchAPI(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Action string
		Models []string
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	var err error
	switch q.Action {
	case "start":
		err = startBench(q.Models)
	case "cancel":
		cancelBench()
	case "status":
	default:
		err = errors.New("Unknown action")
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	v := benchStatus("speed")
	v["runs"], v["tokens"] = benchRuns, benchTokens
	v["results"] = benchHistory()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
