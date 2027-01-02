package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed index.html
var page string

//go:embed chat.js
var chatScript string

//go:embed language.js
var languageScript string

//go:embed agent.js
var agentScript string

//go:embed agent.gbnf
var agentGrammar string

//go:embed agentcore.js
var agentCoreScript string

//go:embed project.js
var projectScript string

//go:embed hub.js
var hubScript string

//go:embed bench.js
var benchScript string

//go:embed perf.js
var perfScript string

//go:embed settings.js
var settingsScript string

//go:embed profiles.js
var profilesScript string

//go:embed sendplan.js
var sendPlanScript string

//go:embed host.js
var hostScript string

//go:embed experiment.js
var experimentScript string

//go:embed link.js
var linkScript string

//go:embed review.js
var reviewScript string

//go:embed docs.js
var docsScript string

//go:embed backup.js
var backupScript string

//go:embed quit.js
var quitScript string

//go:embed effects.js
var effectsScript string

//go:embed extras.js
var extrasScript string

var addr = "127.0.0.1:17831"

type Config struct {
	Model       string
	Context     int
	Temperature float64
}

var cfg = Config{"", 8192, 0.7}
var lock sync.Mutex
var state = "대기"
var logs []string
var child *exec.Cmd
var done chan struct{}
var endpoint, key string
var token = random()
var quit = make(chan os.Signal, 1)

func random() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

// echo shows log lines in the console window once it is set up.
var echo func(string)

func event(s string) {
	line := time.Now().Format("15:04:05") + "  " + s
	logs = append(logs, line)
	if echo != nil {
		echo(line)
	}
	if len(logs) > 200 {
		logs = logs[1:]
	}
}
func models() []string {
	out := []string{}
	root, e := filepath.EvalSymlinks("models")
	if e != nil || root != "models" {
		return out
	}
	entries, _ := os.ReadDir("models")
	for _, f := range entries {
		name := strings.ToLower(f.Name())
		// mmproj files give a model eyes; they are not models of their own.
		if f.Type().IsRegular() && strings.HasSuffix(name, ".gguf") && !strings.Contains(name, "mmproj") {
			out = append(out, f.Name())
		}
	}
	return out
}
func valid(c Config) bool {
	if c.Temperature < 0 || c.Temperature > 2 || (c.Context != 1024 && c.Context != 2048 && c.Context != 4096 && c.Context != 8192 && c.Context != 16384) {
		return false
	}
	for _, m := range models() {
		if m == c.Model {
			return true
		}
	}
	return false
}
func stop() {
	if child != nil {
		child.Process.Kill()
		<-done
		child = nil
	}
}
func launch(c Config, gpuID string) bool {
	if !valid(c) {
		return false
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return false
	}
	port := fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	endpoint = "http://127.0.0.1:" + port
	key = random()
	gpu := gpuID != ""
	exe := executable(gpu)
	args := []string{"--host", "127.0.0.1", "--port", port, "--api-key", key, "-m", filepath.Join("models", c.Model), "-c", fmt.Sprint(c.Context), "-np", "1"}
	// Repeated text, as in code edits, is predicted from what is already there.
	if !measuring.Load() {
		args = append(args, "--spec-type", "ngram-mod")
	}
	if projector := projectorFor(c.Model); projector != "" {
		args = append(args, "--mmproj", filepath.Join("models", projector))
	}
	if gpu {
		args = append(args, "--device", gpuID, "-ngl", "99", "-lv", "5", "--log-colors", "off")
	} else {
		args = append(args, "-ngl", "0")
	}
	cmd := exec.Command(exe, args...)
	hideWindow(cmd)
	cmd.Env = engineEnv(exe)
	stats := new(engineLog)
	cmd.Stderr = stats
	if cmd.Start() != nil {
		return false
	}
	child = cmd
	d := make(chan struct{})
	done = d
	go func() { cmd.Wait(); close(d) }()
	client := http.Client{Timeout: time.Second}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-d:
			child = nil
			return false
		case <-time.After(250 * time.Millisecond):
		}
		req, _ := http.NewRequest("GET", endpoint+"/health", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		r, e := client.Do(req)
		if e == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				if gpu && !stats.gpu.Load() {
					stop()
					return false
				}
				return true
			}
		}
	}
	stop()
	return false
}
func persist(c Config) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	if e := os.WriteFile("config/settings.tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename("config/settings.tmp", "config/settings.json")
}

// lock held on entry. Only this worker owns the engine while loading.
func load(c Config) {
	old := cfg
	state = "로딩"
	device = "확인 중"
	event("실행 장치 자동 감지 · " + c.Model)
	go func() {
		stop()
		actual := start(c)
		ok := actual != ""
		saveFailed := false
		if ok && persist(c) != nil {
			stop()
			ok = false
			saveFailed = true
		}
		restored := false
		if !ok && old != c {
			actual = start(old)
			restored = actual != ""
		}
		lock.Lock()
		defer lock.Unlock()
		device = actual
		if saveFailed {
			event("설정 저장 실패")
		}
		if ok {
			cfg = c
			state, lastUsed = "준비", time.Now()
			event("모델 준비 완료 · " + device)
		} else if restored {
			state, lastUsed = "준비", time.Now()
			event("로딩 실패 · 이전 모델 복구")
		} else {
			state = "오류"
			event("로딩 실패 · runtime과 GGUF 파일 확인")
		}
	}()
}

type Message struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

// projectorFor finds the vision file of a model: an mmproj file whose name holds
// the model's name up to its quantization, such as gemma-3-4b.
func projectorFor(model string) string {
	entries, _ := os.ReadDir("models")
	stem := strings.ToLower(model)
	for _, cut := range []string{".gguf", "-q2", "-q3", "-q4", "-q5", "-q6", "-q8", "-f16", "-it", "-instruct"} {
		if i := strings.LastIndex(stem, cut); i > 0 {
			stem = stem[:i]
		}
	}
	for _, f := range entries {
		name := strings.ToLower(f.Name())
		if f.Type().IsRegular() && strings.Contains(name, "mmproj") && strings.HasSuffix(name, ".gguf") && strings.Contains(name, stem) {
			return f.Name()
		}
	}
	return ""
}

// engineMessages turns attached images into the content parts the engine reads.
func engineMessages(msgs []Message) []any {
	out := []any{}
	for _, m := range msgs {
		if len(m.Images) == 0 {
			out = append(out, map[string]string{"role": m.Role, "content": m.Content})
			continue
		}
		parts := []any{map[string]any{"type": "text", "text": m.Content}}
		for _, data := range m.Images {
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": data}})
		}
		out = append(out, map[string]any{"role": m.Role, "content": parts})
	}
	return out
}

func servePage(w http.ResponseWriter, token string, isRemote bool) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; font-src data:; img-src data: blob:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Content-Type", "text/html;charset=utf-8")
	out := strings.Replace(page, "__TOKEN__", token, 1)
	out = strings.Replace(out, "__HOST__", thisHost().ID, 1)
	if isRemote {
		out = strings.Replace(out, "<html", "<html data-remote", 1)
	}
	io.WriteString(w, out)
}

func api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.Host == addr && strings.HasPrefix(r.URL.Path, "/v1/") {
		openAPI(w, r)
		return
	}
	origin := r.Header.Get("Origin")
	if r.Host != addr || (origin != "" && origin != "http://"+addr) {
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == "/" && r.Method == "GET" {
		servePage(w, token, false)
		return
	}
	if r.Header.Get("X-Qook") != token {
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == "/api/presence" {
		presence.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/api/speech" {
		speech(w, r)
		return
	}
	if r.URL.Path == "/api/pdf" {
		pdfAPI(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if r.URL.Path == "/api/project" {
		projects.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/api/update" {
		updateAPI(w, r)
		return
	}
	if r.URL.Path == "/api/perf" {
		perfAPI(w, r)
		return
	}
	if r.URL.Path == "/api/bench" {
		benchAPI(w, r)
		return
	}
	if r.URL.Path == "/api/eval" {
		evalAPI(w, r)
		return
	}
	if r.URL.Path == "/api/link" {
		linkAPI(w, r)
		return
	}
	if r.URL.Path == "/api/hub" {
		hubAPI(w, r)
		return
	}
	if r.URL.Path == "/api/features" || r.URL.Path == "/api/tools" || r.URL.Path == "/api/tool" {
		extraAPI(w, r)
		return
	}
	engineAPI(w, r)
}

// engineAPI serves what reads or changes the engine. The caller has already
// checked who is asking.
func engineAPI(w http.ResponseWriter, r *http.Request) {
	var c Config
	var msgs []Message
	if r.Method == "POST" {
		if r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(415)
			return
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var dst any = &c
		if r.URL.Path == "/api/chat" {
			dst = &msgs
		}
		if dec.Decode(dst) != nil {
			w.WriteHeader(400)
			return
		}
	}
	lock.Lock()
	defer lock.Unlock()
	if state == "준비" {
		select {
		case <-done:
			state = "오류"
			event("엔진 종료 · 다시 불러오세요")
		default:
		}
	}
	if r.Method == "GET" && r.URL.Path == "/api/state" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"state": state, "device": device, "ram": ramMiB(), "gpu": gpuReading.Load(), "voice": voiceReady(), "version": version, "queue": queuedIDs(), "hostName": thisHost().Name, "config": cfg, "models": models(), "logs": logs, "vision": projectorFor(cfg.Model) != ""})
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(404)
		return
	}
	if r.URL.Path == "/api/chat" {
		since := time.Now()
		if len(msgs) > 0 {
			wake(r.Context())
		}
		if why := busyReason(); why != "" {
			if id := r.URL.Query().Get("wait"); id != "" && len(id) <= 64 && why != "no_model" {
				why = waitTurn(r.Context(), id)
			}
			if why != "" {
				note(sender(r), "chat", why, since)
				refuse(w, 409, why)
				return
			}
		}
	}
	// Quitting is allowed while measuring; it ends the measurement.
	if state == "로딩" || state == "생성 중" || (state == measuringState && r.URL.Path != "/api/shutdown") {
		w.WriteHeader(409)
		return
	}
	switch r.URL.Path {
	case "/api/shutdown":
		requestQuit()
	case "/api/load":
		if strings.HasPrefix(strings.ToLower(c.Model), "phi-3-mini-4k") && c.Context > 4096 {
			c.Context = 4096
		}
		if !valid(c) {
			w.WriteHeader(400)
			return
		}
		if state == "준비" && cfg.Model == c.Model && cfg.Context == c.Context {
			if persist(c) != nil {
				w.WriteHeader(500)
				return
			}
			cfg = c
			event("생성 설정 적용")
			return
		}
		load(c)
		w.WriteHeader(202)
	case "/api/chat":
		if state != "준비" || len(msgs) == 0 {
			w.WriteHeader(503)
			return
		}
		think := r.URL.Query().Get("think") == "1"
		if !think && strings.Contains(strings.ToLower(cfg.Model), "qwen3") {
			msgs[len(msgs)-1].Content += " /no_think"
		}
		if len(msgs)%2 != 1 {
			w.WriteHeader(400)
			return
		}
		for i, m := range msgs {
			if (i%2 == 0 && m.Role != "user") || (i%2 == 1 && m.Role != "assistant") {
				w.WriteHeader(400)
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		state = "생성 중"
		model := cfg.Model
		event("생성 시작")
		lock.Unlock()
		now := time.Now()
		result := "생성 실패"
		defer func() {
			lock.Lock()
			state, lastUsed = "준비", time.Now()
			event(fmt.Sprintf("%s · %.2fs", result, time.Since(now).Seconds()))
			outcome := "failed"
			if result == "생성 완료" {
				outcome = "ok"
			}
			note(sender(r), "chat", outcome, now)
		}()
		// Code requests use the remaining context and stay close to deterministic.
		maxOutput, temperature := 2048, cfg.Temperature
		if r.URL.Query().Get("full") == "1" {
			maxOutput, temperature = cfg.Context, min(temperature, 0.2)
		}
		// Tool descriptions take room too, so they are known before fitting.
		tools := []any{}
		if r.URL.Query().Get("tools") == "1" {
			defs, _ := toolList()
			for _, d := range defs {
				tools = append(tools, map[string]any{"type": "function", "function": d})
			}
		}
		skip, maxOut, e := fit(msgs, cfg.Context, maxOutput, func(m []Message) (int, error) { return promptSize(ctx, m, tools) })
		if e != nil {
			w.WriteHeader(502)
			return
		}
		if maxOut < 64 {
			w.WriteHeader(413)
			return
		}
		w.Header().Set("X-Dropped-Pairs", fmt.Sprint(skip))
		// The page cannot see the tool descriptions, so their size is measured here.
		if len(tools) > 0 {
			with, a := promptSize(ctx, msgs[2*skip:], tools)
			without, b := promptSize(ctx, msgs[2*skip:], nil)
			if a == nil && b == nil && with > without {
				w.Header().Set("X-Tool-Tokens", fmt.Sprint(with-without))
			}
		}
		body := map[string]any{"messages": engineMessages(msgs[2*skip:]), "stream": true, "stream_options": map[string]bool{"include_usage": true}, "max_tokens": maxOut, "temperature": temperature}
		if r.URL.Query().Get("agent") == "1" {
			body["grammar"] = agentGrammar
		}
		if len(tools) > 0 {
			body["tools"] = tools
		}
		b, _ := json.Marshal(body)
		req, _ := http.NewRequestWithContext(ctx, "POST", endpoint+"/v1/chat/completions", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		res, e := http.DefaultClient.Do(req)
		if e != nil {
			w.WriteHeader(502)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			w.WriteHeader(res.StatusCode)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		result = "중단"
		tap := &answerTap{sampler: sampler{since: now}}
		defer tap.record(model)
		if relay(w, io.TeeReader(res.Body, tap)) {
			result = "생성 완료"
		}
	default:
		w.WriteHeader(404)
	}
}

// firstModel picks what to load when nothing was chosen: a model that is not
// left out by default, the smallest recommended one first.
func firstModel(installed []string) string {
	for _, m := range installed {
		if strings.Contains(strings.ToLower(m), "gemma-3-1b-it") {
			return m
		}
	}
	for _, m := range installed {
		if !fromChina(m) {
			return m
		}
	}
	return installed[0]
}

// startConfig returns what to load at startup. kept reports whether the saved
// settings were used as they are.
func startConfig(saved []byte, installed []string) (Config, bool) {
	var c Config
	if json.Unmarshal(saved, &c) == nil && valid(c) {
		return c, true
	}
	if len(installed) == 0 {
		return Config{}, false
	}
	next := cfg
	next.Model = firstModel(installed)
	// Keep the other saved values when only the model is gone.
	c.Model = next.Model
	if valid(c) {
		return c, false
	}
	return next, false
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--export-old" {
		serveExport()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--stop" {
		if err := stopRunning(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("QOOK 종료 요청 완료")
		return
	}
	page = strings.Replace(page, "/*CHAT_SCRIPT*/", languageScript+"\n"+hostScript+"\n"+chatScript+"\n"+agentScript+"\n"+agentCoreScript+"\n"+projectScript+"\n"+extrasScript+"\n"+hubScript+"\n"+benchScript+"\n"+experimentScript+"\n"+linkScript+"\n"+reviewScript+"\n"+docsScript+"\n"+backupScript+"\n"+perfScript+"\n"+settingsScript+"\n"+profilesScript+"\n"+sendPlanScript+"\n"+quitScript+"\n"+effectsScript, 1)
	var startup *workspace
	if len(os.Args) > 1 && os.Args[1] == "--project" {
		if len(os.Args) != 3 {
			startupError("Usage: qook-llm-host --project PATH")
			return
		}
		var err error
		if startup, err = projects.connect(os.Args[2]); err != nil {
			startupError(err.Error())
			return
		}
	}
	exe, _ := os.Executable()
	if os.Chdir(filepath.Dir(exe)) != nil {
		startupError("실행 파일 폴더를 열 수 없습니다.")
		return
	}
	os.MkdirAll("config", 0700)
	os.MkdirAll("models", 0700)
	l, e := net.Listen("tcp4", addr)
	if e != nil {
		if startup != nil {
			startupError("Stop QOOK before using --project")
			return
		}
		if alreadyRunning() {
			openApp()
		} else {
			startupError("포트 17831을 사용할 수 없습니다. 다른 프로그램의 사용 여부를 확인하세요.")
		}
		return
	}
	showConsole(filepath.Dir(exe))
	if startup != nil {
		fmt.Println("   Project:", startup.location, "\n   Code Agent pairing code:", startup.pair)
	}
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	setIdle(loadFeatures().Idle)
	lock.Lock()
	event("관리자 시작")
	b, e := os.ReadFile("config/settings.json")
	c, kept := startConfig(b, models())
	if e == nil && !kept {
		os.WriteFile("config/settings.invalid-"+random()+".json", b, 0600)
		event("저장한 설정을 쓸 수 없어 기본 모델을 선택")
	}
	if c.Model != "" {
		load(c)
	}
	lock.Unlock()
	srv := http.Server{Handler: http.HandlerFunc(api), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	go monitor()
	go watchIdle()
	go watchPerf()
	go srv.Serve(l)
	removeTray, shown := startTray(showApp, requestQuit)
	if shown {
		lock.Lock()
		event("트레이 아이콘 표시")
		lock.Unlock()
	}
	openApp()
	if f := loadFeatures(); f.LAN {
		if f.LANCode == "" {
			f.LANCode = pairingCode()
			saveFeatures(f)
		}
		if err := remote.set(true, f.LANCode); err != nil {
			lock.Lock()
			event("같은 네트워크 접속을 열지 못함")
			lock.Unlock()
		}
	}
	<-quit
	cancelBench()
	remote.set(false, "")
	stopMCP()
	removeTray()
	srv.Close()
	for {
		lock.Lock()
		if state != "로딩" && state != measuringState {
			stop()
			lock.Unlock()
			break
		}
		lock.Unlock()
		time.Sleep(time.Millisecond * 100)
	}
}
