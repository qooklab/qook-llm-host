package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCreateSourceNeverReplaces(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := createSource(root, change{Path: "a.py", Text: "first"}); err != nil {
		t.Fatal(err)
	}
	if err := createSource(root, change{Path: "a.py", Text: "second"}); err == nil {
		t.Fatal("replaced an existing file")
	}
	if f, err := readSource(root, "a.py"); err != nil || f.Text != "first" {
		t.Fatal(f, err)
	}
}

func TestSourceLimits(t *testing.T) {
	d := t.TempDir()
	root, err := os.OpenRoot(d)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for name, text := range map[string]string{"big.py": strings.Repeat("a", 128<<10+1), "bin.py": "a\x00b", "bad.py": "\xff"} {
		if err := createSource(root, change{Path: name, Text: text}); err != nil {
			t.Fatal(err)
		}
		if _, err := readSource(root, name); err == nil {
			t.Fatal("accepted", name)
		}
	}
	for _, line := range []string{"", "  ", "a\nb", strings.Repeat("a", 4097)} {
		if _, err := runProject(t.Context(), d, line); err == nil {
			t.Fatalf("accepted command %q", line)
		}
	}
}

func TestSearch(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for name, text := range map[string]string{"a.py": "x = 1\ndef Target():\n", ".env": "target=secret"} {
		if err := createSource(root, change{Path: name, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	hits, err := searchProject(root, "target")
	if err != nil || len(hits) != 1 || hits[0] != "a.py:2: def Target():" {
		t.Fatal(hits, err)
	}
	if _, err := searchProject(root, " "); err == nil {
		t.Fatal("empty search")
	}
}

// Drives /api/chat against a stand-in for llama-server.
func TestChat(t *testing.T) {
	var sent string
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apply-template":
			io.WriteString(w, `{"prompt":"p"}`)
		case "/tokenize":
			io.WriteString(w, `{"tokens":[1,2,3]}`)
		default:
			b, _ := io.ReadAll(r.Body)
			sent = string(b)
			io.WriteString(w, "data: [DONE]\n\n")
		}
	}))
	defer engine.Close()
	oldEndpoint, oldState, oldConfig, oldDone := endpoint, state, cfg, done
	defer func() { endpoint, state, cfg, done = oldEndpoint, oldState, oldConfig, oldDone }()
	endpoint, state, done = engine.URL, "준비", make(chan struct{})
	cfg = Config{"model.gguf", 8192, 0}

	post := func(url, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+addr+url, strings.NewReader(body))
		r.Header.Set("X-Qook", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api(w, r)
		return w
	}
	question := `[{"role":"user","content":"hi"}]`
	for url, limit := range map[string]string{"/api/chat": `"max_tokens":2048`, "/api/chat?full=1": `"max_tokens":8157`} {
		if w := post(url, question); w.Code != 200 || !strings.Contains(w.Body.String(), "[DONE]") || !strings.Contains(sent, limit) {
			t.Fatal(url, w.Code, sent)
		}
	}
	if w := post("/api/chat", `[{"role":"system","content":"x"}]`); w.Code != 400 {
		t.Fatal("role accepted", w.Code)
	}
}
