package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Model Hub: search Hugging Face for GGUF files, download one with resume and a
// hash check, and remove installed ones. Nothing is sent until the user asks.
var hubBase = "https://huggingface.co"

var repoName = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*/[A-Za-z0-9][\w.-]*$`)
var modelFile = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*\.gguf$`)
var splitPart = regexp.MustCompile(`-\d{5}-of-\d{5}`)
var quantName = regexp.MustCompile(`(?i)(?:^|[-_.])(IQ\d\w*?|Q\d(?:_[0-9A-Z]+)*|BF16|F16|F32)(?:[-_.]gguf|$|\.)`)

// Developers and model families from China are left out unless asked for. The
// names also catch fine-tunes and conversions that keep them.
var chinese = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(qwen|qwq|alibaba|deepseek|baichuan|zhipu|thudm|zai-org|chatglm|glm|internlm|openbmb|minicpm|moonshot|kimi|minimax|stepfun|tencent|hunyuan|baidu|ernie|bytedance|doubao|seed-oss|xiaomi|mimo|baai|bge-|skywork|xverse|telechat|inclusionai|01-ai|yi-\d|infinigence)`)

func fromChina(texts ...string) bool {
	return slices.ContainsFunc(texts, chinese.MatchString)
}

var countries = map[string]string{
	"google": "미국", "meta-llama": "미국", "microsoft": "미국", "nvidia": "미국", "ibm-granite": "미국",
	"allenai": "미국", "openai": "미국", "liquidai": "미국", "mistralai": "프랑스", "huggingfacetb": "프랑스",
	"lgai-exaone": "한국", "naver-hyperclovax": "한국", "upstage": "한국", "kakaocorp": "한국", "skt": "한국", "coherelabs": "캐나다",
}

type hubModel struct {
	Repo      string   `json:"repo"`
	Developer string   `json:"developer"`
	Country   string   `json:"country"`
	Created   string   `json:"created"`
	Downloads int      `json:"downloads"`
	License   string   `json:"license"`
	Languages []string `json:"languages"`
	Abilities []string `json:"abilities"`
	Gated     bool     `json:"gated"`
	Params    float64  `json:"params,omitempty"`
	Context   int      `json:"context,omitempty"`
	Arch      string   `json:"arch,omitempty"`
	// NoChat marks a file that declares no chat template, as base models do.
	NoChat   bool      `json:"noChat,omitempty"`
	Revision string    `json:"revision,omitempty"`
	Files    []hubGGUF `json:"files,omitempty"`
}

type hubGGUF struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Quant     string `json:"quant"`
	Vision    bool   `json:"vision"` // an mmproj file, not a model of its own
	Installed bool   `json:"installed"`
}

type hubAnswer struct {
	ID        string   `json:"id"`
	Author    string   `json:"author"`
	SHA       string   `json:"sha"`
	CreatedAt string   `json:"createdAt"`
	Downloads int      `json:"downloads"`
	Tags      []string `json:"tags"`
	Pipeline  string   `json:"pipeline_tag"`
	Gated     any      `json:"gated"`
	Card      struct {
		License  any `json:"license"`
		Language any `json:"language"`
	} `json:"cardData"`
	GGUF struct {
		Total   float64 `json:"total"`
		Arch    string  `json:"architecture"`
		Context int     `json:"context_length"`
		Chat    string  `json:"chat_template"`
	} `json:"gguf"`
	Siblings []struct {
		Name string `json:"rfilename"`
		LFS  *struct {
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"lfs"`
	} `json:"siblings"`
}

func hubGet(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", hubBase+path, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("Hugging Face에 연결할 수 없습니다")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Hugging Face 응답 %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

func words(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		out := []string{}
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func baseModels(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		if rest, ok := strings.CutPrefix(t, "base_model:"); ok {
			if i := strings.LastIndexByte(rest, ':'); i >= 0 {
				rest = rest[i+1:]
			}
			if repoName.MatchString(rest) && !slices.Contains(out, rest) {
				out = append(out, rest)
			}
		}
	}
	return out
}

// describe reads what the publisher declared; nothing here is measured.
func describe(a hubAnswer) hubModel {
	m := hubModel{Repo: a.ID, Downloads: a.Downloads, Gated: a.Gated != nil && a.Gated != false, Languages: words(a.Card.Language), Abilities: []string{}}
	developer := a.Author
	if developer == "" {
		developer, _, _ = strings.Cut(a.ID, "/")
	}
	if base := baseModels(a.Tags); len(base) > 0 {
		developer, _, _ = strings.Cut(base[0], "/")
	}
	m.Developer, m.Country = developer, countries[strings.ToLower(developer)]
	if len(a.CreatedAt) >= 10 {
		m.Created = a.CreatedAt[:10]
	}
	if license := words(a.Card.License); len(license) > 0 {
		m.License = license[0]
	}
	has := func(names ...string) bool {
		return slices.ContainsFunc(a.Tags, func(t string) bool { return slices.Contains(names, strings.ToLower(t)) })
	}
	for _, t := range a.Tags {
		if rest, ok := strings.CutPrefix(t, "license:"); ok && m.License == "" {
			m.License = rest
		}
	}
	if has("code", "coder") || strings.Contains(strings.ToLower(a.ID), "code") {
		m.Abilities = append(m.Abilities, "code")
	}
	if has("reasoning", "thinking") {
		m.Abilities = append(m.Abilities, "reasoning")
	}
	if has("tool-use", "tool-calling", "function-calling") {
		m.Abilities = append(m.Abilities, "tools")
	}
	if a.Pipeline == "image-text-to-text" {
		m.Abilities = append(m.Abilities, "vision")
	}
	return m
}

func hubSearch(ctx context.Context, query string, all bool) (any, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 100 {
		return nil, errors.New("검색어를 입력하세요")
	}
	var found []hubAnswer
	if err := hubGet(ctx, "/api/models?filter=gguf&sort=downloads&limit=40&full=true&search="+url.QueryEscape(query), &found); err != nil {
		return nil, err
	}
	out, hidden := []hubModel{}, 0
	for _, a := range found {
		if !repoName.MatchString(a.ID) {
			continue
		}
		if !all && fromChina(append(baseModels(a.Tags), a.ID)...) {
			hidden++
			continue
		}
		out = append(out, describe(a))
	}
	return map[string]any{"models": out, "hidden": hidden}, nil
}

// hubFiles describes one repository and the files that can be downloaded.
func hubFiles(ctx context.Context, repo string, all bool) (hubModel, error) {
	var m hubModel
	if !repoName.MatchString(repo) {
		return m, errors.New("Invalid repository")
	}
	var a hubAnswer
	if err := hubGet(ctx, "/api/models/"+repo+"?blobs=true", &a); err != nil {
		return m, err
	}
	a.ID = repo
	m = describe(a)
	base := baseModels(a.Tags)
	if !all && fromChina(append(base, repo, a.GGUF.Arch)...) {
		return m, errors.New("중국 개발사 모델은 기본으로 제외합니다")
	}
	// A conversion often states its license and languages only at the source.
	if len(base) > 0 && (m.License == "" || len(m.Languages) == 0) {
		var source hubAnswer
		if hubGet(ctx, "/api/models/"+base[0], &source) == nil {
			source.ID = base[0]
			s := describe(source)
			if m.License == "" {
				m.License = s.License
			}
			if len(m.Languages) == 0 {
				m.Languages = s.Languages
			}
		}
	}
	m.Params, m.Context, m.Arch, m.Revision = a.GGUF.Total, a.GGUF.Context, a.GGUF.Arch, a.SHA
	m.NoChat = a.GGUF.Arch != "" && a.GGUF.Chat == ""
	m.Files = []hubGGUF{}
	for _, f := range a.Siblings {
		if f.LFS == nil || !modelFile.MatchString(f.Name) || splitPart.MatchString(f.Name) {
			continue
		}
		g := hubGGUF{Name: f.Name, Size: f.LFS.Size, SHA256: f.LFS.SHA256, Vision: strings.Contains(strings.ToLower(f.Name), "mmproj")}
		if q := quantName.FindStringSubmatch(f.Name); q != nil {
			g.Quant = strings.ToUpper(q[1])
		}
		_, err := os.Stat(filepath.Join("models", f.Name))
		g.Installed = err == nil
		m.Files = append(m.Files, g)
	}
	return m, nil
}

// One download at a time. The partial file and what it should become are kept,
// so that it can go on after a pause or a restart.
type download struct {
	Repo     string `json:"repo"`
	File     string `json:"file"`
	Revision string `json:"revision"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Done     int64  `json:"done"`
	State    string `json:"state"` // downloading, verifying, paused, done, error
	Message  string `json:"message,omitempty"`
}

var hub struct {
	sync.Mutex
	job    download
	cancel context.CancelFunc
	done   chan struct{} // closed when the writer has let go of the file
}

// settle waits for a paused or cancelled writer to close its file.
func settle() {
	hub.Lock()
	done := hub.done
	hub.Unlock()
	if done != nil {
		<-done
	}
}

func busyDownloading() bool {
	hub.Lock()
	defer hub.Unlock()
	return hub.job.State == "downloading" || hub.job.State == "verifying"
}

func partFile(file string) string { return filepath.Join("models", file+".part") }

func hubStatus() []download {
	hub.Lock()
	job := hub.job
	hub.Unlock()
	list := []download{}
	if job.File != "" {
		list = append(list, job)
	}
	saved, _ := filepath.Glob(filepath.Join("models", "*.part.json"))
	for _, name := range saved {
		var d download
		b, err := os.ReadFile(name)
		if err != nil || json.Unmarshal(b, &d) != nil || d.File == job.File {
			continue
		}
		if st, err := os.Stat(partFile(d.File)); err == nil {
			d.Done, d.State = st.Size(), "paused"
			list = append(list, d)
		}
	}
	return list
}

// startDownload takes the size and hash from the repository, not from the page.
func startDownload(ctx context.Context, repo, file string, all bool) error {
	m, err := hubFiles(ctx, repo, all)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(m.Files, func(f hubGGUF) bool { return f.Name == file })
	if i < 0 || m.Files[i].SHA256 == "" || m.Files[i].Size <= 0 || !repoName.MatchString(repo) || m.Revision == "" {
		return errors.New("내려받을 수 없는 파일입니다")
	}
	f := m.Files[i]
	if f.Installed {
		return errors.New("같은 이름의 파일이 이미 있습니다")
	}
	if !busyDownloading() {
		settle()
	}
	hub.Lock()
	defer hub.Unlock()
	if hub.job.State == "downloading" || hub.job.State == "verifying" {
		return errors.New("다른 파일을 받는 중입니다")
	}
	job := download{Repo: repo, File: file, Revision: m.Revision, SHA256: f.SHA256, Size: f.Size, State: "downloading"}
	b, _ := json.Marshal(job)
	if err := os.MkdirAll("models", 0700); err != nil {
		return err
	}
	if err := os.WriteFile(partFile(file)+".json", b, 0600); err != nil {
		return err
	}
	run, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	hub.job, hub.cancel, hub.done = job, cancel, done
	go func() {
		defer close(done)
		err := fetch(run, job)
		hub.Lock()
		defer hub.Unlock()
		cancel()
		switch {
		case hub.job.File != job.File || hub.job.State == "paused":
		case err != nil:
			hub.job.State, hub.job.Message = "error", err.Error()
		default:
			hub.job.State, hub.job.Done = "done", job.Size
			lock.Lock()
			event("모델 내려받기 완료 · " + job.File)
			lock.Unlock()
		}
	}()
	return nil
}

func progress(file string, done int64, state string) {
	hub.Lock()
	defer hub.Unlock()
	if hub.job.File == file && hub.job.State != "paused" {
		hub.job.Done, hub.job.State = done, state
	}
}

func fetch(ctx context.Context, job download) error {
	part := partFile(job.File)
	out, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	have, err := out.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if have < job.Size {
		// A connection that goes quiet is given up; the part stays for later.
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		stall := time.AfterFunc(90*time.Second, stop)
		defer stall.Stop()
		req, err := http.NewRequestWithContext(ctx, "GET", hubBase+"/"+job.Repo+"/resolve/"+url.PathEscape(job.Revision)+"/"+url.PathEscape(job.File), nil)
		if err != nil {
			return err
		}
		if have > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return errors.New("연결이 끊겼습니다. 이어받기를 누르세요")
		}
		defer res.Body.Close()
		switch {
		case res.StatusCode == 401 || res.StatusCode == 403:
			return errors.New("배포처의 동의가 필요한 모델입니다")
		case res.StatusCode == 200:
			if have, err = 0, out.Truncate(0); err != nil {
				return err
			}
			if _, err = out.Seek(0, io.SeekStart); err != nil {
				return err
			}
		case res.StatusCode != 206 || !strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
			return fmt.Errorf("Hugging Face 응답 %d", res.StatusCode)
		}
		buf := make([]byte, 256<<10)
		for have <= job.Size {
			n, err := res.Body.Read(buf)
			if n > 0 {
				stall.Reset(90 * time.Second)
				if _, err := out.Write(buf[:n]); err != nil {
					return err
				}
				have += int64(n)
				progress(job.File, have, "downloading")
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return errors.New("연결이 끊겼습니다. 이어받기를 누르세요")
			}
		}
	}
	if have < job.Size {
		return errors.New("연결이 끊겼습니다. 이어받기를 누르세요")
	}
	progress(job.File, have, "verifying")
	sum := sha256.New()
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(sum, out); err != nil {
		return err
	}
	out.Close()
	if have != job.Size || fmt.Sprintf("%x", sum.Sum(nil)) != strings.ToLower(job.SHA256) {
		os.Remove(part)
		os.Remove(part + ".json")
		return errors.New("파일 검증에 실패해 지웠습니다. 다시 받아 주세요")
	}
	final := filepath.Join("models", job.File)
	if _, err := os.Lstat(final); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("같은 이름의 파일이 이미 있습니다")
	}
	if err := os.Rename(part, final); err != nil {
		return err
	}
	return os.Remove(part + ".json")
}

// pauseDownload keeps the part; cancelDownload removes it.
func pauseDownload() {
	hub.Lock()
	defer hub.Unlock()
	if hub.job.State == "downloading" {
		hub.job.State = "paused"
		hub.cancel()
	}
}

func cancelDownload(file string) error {
	if !modelFile.MatchString(file) {
		return errors.New("Invalid file")
	}
	hub.Lock()
	active := hub.job.File == file
	if active {
		if hub.job.State == "verifying" {
			hub.Unlock()
			return errors.New("검증 중입니다")
		}
		if hub.cancel != nil {
			hub.cancel()
		}
		hub.job = download{}
	}
	hub.Unlock()
	if active {
		settle()
	}
	os.Remove(partFile(file) + ".json")
	if err := os.Remove(partFile(file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

type installed struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	InUse bool   `json:"inUse"`
}

func installedFiles() []installed {
	lock.Lock()
	current := cfg.Model
	lock.Unlock()
	eyes := ""
	if current != "" {
		eyes = projectorFor(current)
	}
	list := []installed{}
	entries, _ := os.ReadDir("models")
	for _, e := range entries {
		st, err := e.Info()
		if err != nil || !st.Mode().IsRegular() || !strings.HasSuffix(strings.ToLower(e.Name()), ".gguf") {
			continue
		}
		list = append(list, installed{e.Name(), st.Size(), e.Name() == current || e.Name() == eyes})
	}
	return list
}

// removeModel deletes an installed file the user chose, never the one in use.
func removeModel(name string) error {
	for _, f := range installedFiles() {
		if f.Name != name {
			continue
		}
		lock.Lock()
		busy := state == measuringState
		lock.Unlock()
		if busy {
			return errors.New("측정 중에는 지울 수 없습니다")
		}
		if f.InUse {
			return errors.New("사용 중인 모델은 지울 수 없습니다. 다른 모델로 바꾼 뒤 지우세요")
		}
		if err := os.Remove(filepath.Join("models", f.Name)); err != nil {
			return err
		}
		lock.Lock()
		event("모델 삭제 · " + f.Name)
		lock.Unlock()
		return nil
	}
	return errors.New("설치된 파일이 아닙니다")
}

func hubAPI(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Action, Query, Repo, File string
		All                       bool
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	var v any
	var err error
	switch q.Action {
	case "search":
		v, err = hubSearch(r.Context(), q.Query, q.All)
	case "files":
		v, err = hubFiles(r.Context(), q.Repo, q.All)
	case "download":
		err = startDownload(r.Context(), q.Repo, q.File, q.All)
		v = true
	case "pause":
		pauseDownload()
		v = true
	case "cancel":
		err = cancelDownload(q.File)
		v = true
	case "delete":
		err = removeModel(q.File)
		v = true
	case "status":
		total := 0
		if g := gpuReading.Load(); g != nil {
			total = g.Total
		}
		v = map[string]any{"downloads": hubStatus(), "installed": installedFiles(), "gpuMiB": total}
	default:
		err = errors.New("Unknown action")
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
