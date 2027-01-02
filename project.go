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
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type workspace struct {
	root                   *os.Root
	location, secret, pair string
}

// Several folders can be open at once; the key sent with a request decides which
// one it reaches. One lock covers them all, as the page does one thing at a time.
type workspaces struct {
	mu   sync.Mutex
	open []*workspace
}

const maxFolders = 8

var projects workspaces

type change struct{ Path, Version, Text string }
type projectRequest struct {
	Action, Code, Command string
	Remember              bool
	Paths                 []string
	Files                 []change
	Budget                int
	Task, Title           string
}

func (p *workspace) connect(folder string) error {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	if filepath.Dir(abs) == abs || strings.EqualFold(abs, home) {
		return errors.New("Choose a project subdirectory")
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return err
	}
	if p.root != nil {
		p.root.Close()
	}
	p.root = root
	p.location = abs
	p.pair = random()
	p.secret = ""
	return nil
}
func (all *workspaces) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	var q projectRequest
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	// A browser that paired, by dialog or by code, may reopen the folder later.
	q.Remember = true
	// Output of the running command, read while that request is still open.
	if q.Action == "tail" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(live.read(r.Header.Get("X-Project")))
		return
	}
	if !all.mu.TryLock() {
		http.Error(w, "Project busy", 409)
		return
	}
	defer all.mu.Unlock()
	v, err := all.dispatch(r.Context(), q, r.Header.Get("X-Project"))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// connect opens the folder named on the command line, which then waits to be
// paired with its code.
func (all *workspaces) connect(folder string) (*workspace, error) {
	p := new(workspace)
	if err := p.connect(folder); err != nil {
		return nil, err
	}
	return p, all.add(p)
}

// add keeps one entry per folder: reconnecting replaces the earlier key.
func (all *workspaces) add(p *workspace) error {
	kept := []*workspace{}
	for _, old := range all.open {
		if old == p {
			continue
		}
		if sameFolder(old.location, p.location) {
			old.root.Close()
			continue
		}
		kept = append(kept, old)
	}
	if len(kept) >= maxFolders {
		return errors.New("Disconnect a folder first (8 at most)")
	}
	all.open = append(kept, p)
	return nil
}
func sameFolder(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
func (all *workspaces) find(match func(*workspace) bool) *workspace {
	if i := slices.IndexFunc(all.open, match); i >= 0 {
		return all.open[i]
	}
	return nil
}
func (all *workspaces) dispatch(ctx context.Context, q projectRequest, key string) (any, error) {
	missing := errors.New("Connect the project first")
	switch q.Action {
	case "picker", "resume", "pair":
		p := new(workspace)
		if q.Action == "pair" {
			if p = all.find(func(p *workspace) bool { return p.pair != "" && p.pair == q.Code }); p == nil {
				return nil, missing
			}
		}
		v, err := p.dispatch(ctx, q, "")
		if err == nil {
			err = all.add(p)
		}
		if err != nil {
			if q.Action != "pair" && p.root != nil {
				p.root.Close()
			}
			return nil, err
		}
		return v, nil
	}
	p := all.find(func(p *workspace) bool { return key != "" && p.secret == key })
	if p == nil {
		return nil, missing
	}
	v, err := p.dispatch(ctx, q, key)
	if err == nil && q.Action == "close" {
		all.open = slices.DeleteFunc(all.open, func(x *workspace) bool { return x == p })
	}
	return v, err
}
func (p *workspace) dispatch(ctx context.Context, q projectRequest, key string) (any, error) {
	if q.Action == "picker" {
		if runtime.GOOS != "windows" {
			return nil, errors.New("Start QOOK with --project /path and use the connection code")
		}
		if len(q.Code) != 8 || strings.Trim(q.Code, "0123456789abcdef") != "" {
			return nil, errors.New("Invalid pairing ID")
		}
		cmd := exec.CommandContext(ctx, os.Getenv("SystemRoot")+"\\System32\\WindowsPowerShell\\v1.0\\powershell.exe", "-NoProfile", "-STA", "-Command", `Add-Type -AssemblyName System.Windows.Forms
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$d=New-Object Windows.Forms.FolderBrowserDialog
$d.Description="QOOK Code Agent ["+$env:QOOK_ID+"] - Match browser ID. Allow read, write and terminal execution for this trusted project only."
# The owner must really be shown for TopMost to apply; without it the dialog
# opens behind the browser. It is invisible and stays on the taskbar.
$top=New-Object Windows.Forms.Form
$top.Text="QOOK 폴더 선택"
$top.TopMost=$true
$top.Opacity=0
$top.StartPosition='CenterScreen'
$top.Show()
$top.Activate()
if($d.ShowDialog($top) -eq 'OK'){[Console]::Write($d.SelectedPath)}
$top.Close()`)
		cmd.Env = append(os.Environ(), "QOOK_ID="+q.Code)
		consoleless(cmd)
		out, e := cmd.Output()
		if e != nil || len(out) == 0 {
			return nil, errors.New("Folder selection cancelled or unavailable")
		}
		if err := p.connect(string(out)); err != nil {
			return nil, err
		}
		q.Action = "pair"
		q.Code = p.pair
	}
	if q.Action == "resume" {
		folder, err := recall(q.Code)
		if err != nil {
			return nil, err
		}
		if err := p.connect(folder); err != nil {
			return nil, err
		}
		q.Action = "pair"
		q.Code = p.pair
		q.Remember = true
	}
	if q.Action == "pair" && p.pair != "" && q.Code == p.pair {
		p.secret = random()
		p.pair = ""
		reply := map[string]string{"key": p.secret, "root": p.location, "os": runtime.GOOS}
		if q.Remember {
			if resume, err := remember(p.location); err == nil {
				reply["resume"] = resume
			}
		}
		return reply, nil
	}
	if key == "" || p.secret != key || p.root == nil {
		return nil, errors.New("Connect the project first")
	}
	switch q.Action {
	case "close":
		p.secret = ""
		p.root.Close()
		p.root = nil
		forget(p.location)
		return true, nil
	case "delete":
		// Only undoes a file this session created: the content must still match.
		if len(q.Files) != 1 || q.Files[0].Version == "" {
			return nil, errors.New("Choose one unchanged file")
		}
		if err := checkSource(p.root, q.Files[0]); err != nil {
			return nil, err
		}
		return true, p.root.Remove(q.Files[0].Path)
	case "scan":
		return scanProject(p.root)
	case "search":
		return searchProject(p.root, q.Command)
	case "index":
		return buildIndex(ctx, p.root, p.location)
	case "context":
		x, err := buildIndex(ctx, p.root, p.location)
		if err != nil {
			return nil, err
		}
		return pickContext(p.root, x, q.Command, q.Paths, min(max(q.Budget, 0), 8000)), nil
	case "read":
		if len(q.Paths) > 16 {
			return nil, errors.New("Select up to 16 files")
		}
		files := []change{}
		for _, n := range q.Paths {
			f, e := readSource(p.root, n)
			if e != nil {
				return nil, e
			}
			files = append(files, f)
		}
		return files, nil
	case "save":
		if q.Task != "" {
			if err := keepBefore(p.root, p.location, q.Task, q.Title, q.Files); err != nil {
				return nil, fmt.Errorf("Restore point not saved: %w", err)
			}
		}
		return saveSources(p.root, q.Files)
	case "checkpoints":
		return listCheckpoints(p.root, p.location)
	case "restore":
		return restoreCheckpoint(p.root, p.location, q.Task, q.Paths)
	case "run":
		a, e := p.root.Stat(".")
		b, err := os.Stat(p.location)
		if e != nil || err != nil || !os.SameFile(a, b) {
			return nil, errors.New("Project directory changed")
		}
		before := fileStamps(p.root)
		out := new(limitedOutput)
		live.set(key, out)
		defer live.set("", nil)
		result, err := runProject(ctx, p.location, q.Command, out)
		if m, ok := result.(map[string]any); ok {
			m["changed"] = changedFiles(before, fileStamps(p.root))
		}
		return result, err
	case "git":
		return gitStatus(ctx, p.root, p.location)
	case "gitdiff":
		// Command "model" asks for text that may be sent to the model.
		return gitDiff(ctx, p.root, p.location, q.Paths, q.Command == "model")
	case "gitstage", "gitunstage":
		return true, gitStage(ctx, p.root, p.location, q.Paths, q.Action == "gitstage")
	case "gitcommit":
		return gitCommit(ctx, p.root, p.location, q.Command, q.Paths)
	case "gitpush":
		return gitPush(ctx, p.location)
	}
	return nil, errors.New("Unknown action")
}

// The folder dialog is the user's consent, so only the browser that went through
// it receives a key to reopen the folder. The host keeps just the key's hash.
var rememberFile = "config/project.json"

type remembered struct{ Folder, Hash string }

func keyHash(key string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(key))) }

// savedFolders also reads the single entry written by the previous version.
func savedFolders() []remembered {
	b, err := os.ReadFile(rememberFile)
	if err != nil {
		return nil
	}
	var list []remembered
	if json.Unmarshal(b, &list) != nil {
		var one remembered
		if json.Unmarshal(b, &one) == nil && one.Folder != "" {
			list = []remembered{one}
		}
	}
	return list
}
func saveFolders(list []remembered) error {
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return os.WriteFile(rememberFile, b, 0600)
}
func without(folder string) []remembered {
	return slices.DeleteFunc(savedFolders(), func(r remembered) bool { return sameFolder(r.Folder, folder) })
}
func forget(folder string) { saveFolders(without(folder)) }
func remember(folder string) (string, error) {
	key := random()
	list := append(without(folder), remembered{folder, keyHash(key)})
	return key, saveFolders(list[max(0, len(list)-maxFolders):])
}
func recall(key string) (string, error) {
	for _, r := range savedFolders() {
		if key != "" && r.Hash == keyHash(key) {
			return r.Folder, nil
		}
	}
	return "", errors.New("Choose the project folder again")
}
func excluded(name string) bool {
	n := strings.ToLower(name)
	if strings.HasPrefix(n, ".") || strings.HasSuffix(n, " ") || strings.HasSuffix(n, ".") || strings.ContainsAny(n, "\\:\r\n\t|*?<>\"") {
		return true
	}
	switch n {
	case "node_modules", "vendor", "dist", "target", "build", "__pycache__", "venv", "coverage", "bin", "obj":
		return true
	}
	for _, k := range []string{"secret", "credential", "id_rsa", "private_key", "service-account", "service_account"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}
func supported(n string) bool {
	switch strings.ToLower(path.Base(n)) {
	case "dockerfile", "makefile", "go.mod", "cmakelists.txt":
		return true
	}
	return strings.Contains("|js|jsx|ts|tsx|mjs|cjs|py|go|rs|c|h|cpp|hpp|cs|java|kt|swift|dart|rb|php|vue|svelte|html|css|scss|sql|sh|ps1|md|txt|json|toml|yaml|yml|xml|gradle|csproj|sln|", "|"+strings.TrimPrefix(strings.ToLower(path.Ext(n)), ".")+"|") && path.Ext(n) != ""
}
func safePath(root *os.Root, n string) error {
	if !fs.ValidPath(n) || !filepath.IsLocal(n) || len(n) > 400 || !supported(n) {
		return errors.New("Unsupported source path")
	}
	prefix := ""
	for _, part := range strings.Split(n, "/") {
		if excluded(part) {
			return errors.New("Excluded path")
		}
		prefix = path.Join(prefix, part)
		st, e := root.Lstat(prefix)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil || st.Mode()&os.ModeSymlink != 0 || (!st.IsDir() && !st.Mode().IsRegular()) {
			return errors.New("Links and special files are excluded")
		}
	}
	return nil
}
func scanProject(root *os.Root) (any, error) {
	names := []string{}
	skipped := 0
	truncated := false
	ignore := ignoreList(nil).load(root, ".")
	err := fs.WalkDir(root.FS(), ".", func(n string, d fs.DirEntry, e error) error {
		if e != nil {
			skipped++
			return nil
		}
		if n == "." {
			return nil
		}
		if len(names) >= 5000 {
			truncated = true
			return fs.SkipAll
		}
		if excluded(d.Name()) || len(n) > 400 || ignore.match(n, d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			ignore = ignore.load(root, n)
			return nil
		}
		if !d.Type().IsRegular() || !supported(n) {
			return nil
		}
		st, e := d.Info()
		if e != nil || st.Size() > 128<<10 {
			skipped++
			return nil
		}
		names = append(names, n)
		return nil
	})
	return map[string]any{"names": names, "skipped": skipped, "truncated": truncated}, err
}

// fileStamps notes size and time of the project's source files, so that what a
// command changed can be told apart from what the app can restore.
func fileStamps(root *os.Root) map[string]string {
	stamps := map[string]string{}
	v, err := scanProject(root)
	if err != nil {
		return stamps
	}
	for _, n := range v.(map[string]any)["names"].([]string) {
		if st, err := root.Stat(n); err == nil {
			stamps[n] = fmt.Sprint(st.Size(), " ", st.ModTime().UnixNano())
		}
	}
	return stamps
}

// changedFiles lists files added, removed or rewritten, at most 50.
func changedFiles(before, after map[string]string) []string {
	changed := []string{}
	for n, s := range after {
		if before[n] != s {
			changed = append(changed, n)
		}
	}
	for n := range before {
		if _, ok := after[n]; !ok {
			changed = append(changed, n)
		}
	}
	slices.Sort(changed)
	return changed[:min(len(changed), 50)]
}

// searchProject returns "path:line: text" for up to 60 case-insensitive matches.
func searchProject(root *os.Root, query string) ([]string, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" || len(query) > 200 {
		return nil, errors.New("Enter a search text")
	}
	v, err := scanProject(root)
	if err != nil {
		return nil, err
	}
	hits := []string{}
	for _, n := range v.(map[string]any)["names"].([]string) {
		f, err := readSource(root, n)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(f.Text, "\n") {
			if !strings.Contains(strings.ToLower(line), query) {
				continue
			}
			text := []rune(strings.TrimSpace(line))
			hits = append(hits, fmt.Sprintf("%s:%d: %s", n, i+1, string(text[:min(len(text), 160)])))
			if len(hits) >= 60 {
				return hits, nil
			}
		}
	}
	return hits, nil
}
func readSource(root *os.Root, n string) (change, error) {
	f := change{Path: n}
	if err := safePath(root, n); err != nil {
		return f, err
	}
	r, e := root.Open(n)
	if e != nil {
		return f, e
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, (128<<10)+1))
	if e != nil || len(b) > 128<<10 || !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
		return f, fmt.Errorf("%s: UTF-8, 128 KiB max", n)
	}
	f.Text = string(b)
	f.Version = fmt.Sprintf("%x", sha256.Sum256(b))
	return f, nil
}
func checkSource(root *os.Root, f change) error {
	if err := safePath(root, f.Path); err != nil {
		return err
	}
	old, e := readSource(root, f.Path)
	if f.Version == "" && errors.Is(e, fs.ErrNotExist) {
		return nil
	}
	if e != nil || old.Version != f.Version {
		return fmt.Errorf("File exists or changed: %s", f.Path)
	}
	return nil
}
func saveSources(root *os.Root, files []change) (any, error) {
	if len(files) == 0 || len(files) > 12 {
		return nil, errors.New("Choose 1–12 files")
	}
	seen := map[string]bool{}
	for _, f := range files {
		k := strings.ToLower(f.Path)
		if seen[k] || len(f.Text) > 128<<10 || strings.ContainsRune(f.Text, 0) {
			return nil, errors.New("Duplicate or invalid file")
		}
		seen[k] = true
		if err := checkSource(root, f); err != nil {
			return nil, err
		}
	}
	saved := []string{}
	for _, f := range files {
		if err := writeSource(root, f); err != nil {
			return nil, fmt.Errorf("Saved %v; stopped at %s: %w", saved, f.Path, err)
		}
		saved = append(saved, f.Path)
	}
	return saved, nil
}
func writeSource(root *os.Root, f change) error {
	dir := path.Dir(f.Path)
	if e := root.MkdirAll(dir, 0755); e != nil {
		return e
	}
	if f.Version == "" {
		return createSource(root, f)
	}
	s, e := root.Stat(f.Path)
	if e != nil {
		return e
	}
	tmp := path.Join(dir, ".qook-"+random())
	w, e := root.OpenFile(tmp, os.O_WRONLY|os.O_EXCL|os.O_CREATE, s.Mode().Perm())
	if e != nil {
		return e
	}
	defer root.Remove(tmp)
	_, e = w.WriteString(f.Text)
	closed := w.Close()
	if e != nil {
		return e
	}
	if closed != nil {
		return closed
	}
	if e = checkSource(root, f); e != nil {
		return e
	}
	return root.Rename(tmp, f.Path)
}

// O_EXCL never replaces an existing file and, unlike a hard link, also works
// on exFAT and FAT32 drives.
func createSource(root *os.Root, f change) error {
	w, e := root.OpenFile(f.Path, os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0644)
	if e != nil {
		return e
	}
	_, e = w.WriteString(f.Text)
	if closed := w.Close(); e == nil {
		e = closed
	}
	if e != nil {
		root.Remove(f.Path)
	}
	return e
}

type limitedOutput struct {
	mu  sync.Mutex
	buf []byte
	cut bool
}

type liveOutput struct {
	mu  sync.Mutex
	key string
	out *limitedOutput
}

var live liveOutput

func (l *liveOutput) set(key string, out *limitedOutput) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.key, l.out = key, out
}
func (l *liveOutput) read(key string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.out == nil || key == "" || key != l.key {
		return ""
	}
	l.out.mu.Lock()
	defer l.out.mu.Unlock()
	return string(l.out.buf[max(0, len(l.out.buf)-4000):])
}

func (o *limitedOutput) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := min(len(b), (128<<10)-len(o.buf))
	o.buf = append(o.buf, b[:n]...)
	o.cut = o.cut || n < len(b)
	return len(b), nil
}
func runProject(ctx context.Context, cwd, line string, live ...*limitedOutput) (any, error) {
	if strings.TrimSpace(line) == "" || len(line) > 4096 || strings.ContainsAny(line, "\r\n\x00") {
		return nil, errors.New("Enter one command")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := projectShell(ctx, line)
	cmd.Dir = cwd
	cmd.WaitDelay = 2 * time.Second
	out := new(limitedOutput)
	if len(live) > 0 {
		out = live[0]
	}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	if cmd.ProcessState == nil {
		return nil, err
	}
	return map[string]any{"output": string(out.buf), "exit": cmd.ProcessState.ExitCode(), "timeout": ctx.Err() != nil, "truncated": out.cut}, nil
}
