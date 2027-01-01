package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCalculate(t *testing.T) {
	for text, want := range map[string]float64{"12000*(1-0.15)": 10200, "1,200+5": 1205, "pow(2,10)": 1024, "-sqrt(16)": -4, "010+1": 11, "7%3": 1} {
		if v, err := calculate(text); err != nil || v != want {
			t.Fatal(text, v, err)
		}
	}
	for _, text := range []string{"", "os.Exit(1)", `"a"+"b"`, "1/0", "x+1", strings.Repeat("1+", 200) + "1"} {
		if _, err := calculate(text); err == nil {
			t.Fatal("accepted", text)
		}
	}
}

func TestWebFetchStaysOutside(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("secret")) }))
	defer local.Close()
	for _, address := range []string{local.URL, "http://localhost:1/", "file:///etc/passwd", "http://[::1]/", "http://192.168.0.1/"} {
		if text, err := webFetch(t.Context(), address); err == nil {
			t.Fatal("reached", address, text)
		}
	}
	if got := plainText("<style>a{}</style><p>Hi &amp; bye</p><script>x()</script>"); got != "Hi & bye" {
		t.Fatalf("%q", got)
	}
}

func TestOpenAPIKey(t *testing.T) {
	old := featuresFile
	featuresFile = t.TempDir() + "/features.json"
	defer func() { featuresFile = old }()
	call := func(key, origin string) int {
		r := httptest.NewRequest("GET", "http://"+addr+"/v1/models", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		api(w, r)
		return w.Code
	}
	if call("", "") != 401 {
		t.Fatal("open while off")
	}
	os.WriteFile(featuresFile, []byte(`{"APIKey":"k"}`), 0600)
	if call("k", "") != 200 || call("wrong", "") != 401 || call("k", "http://"+addr) != 401 {
		t.Fatal("key or origin check")
	}
}

func TestProjector(t *testing.T) {
	t.Chdir(t.TempDir())
	os.Mkdir("models", 0700)
	os.WriteFile("models/gemma-3-4b-it-Q4_K_M.gguf", nil, 0600)
	os.WriteFile("models/mmproj-gemma-3-4b-it-f16.gguf", nil, 0600)
	if len(models()) != 1 || projectorFor("gemma-3-4b-it-Q4_K_M.gguf") == "" || projectorFor("Qwen3-4B-Q4_K_M.gguf") != "" {
		t.Fatal(models())
	}
}

func TestRemoteAccessIsChatOnly(t *testing.T) {
	s := &lanServer{host: "192.168.0.9:17832", code: "abc", token: "phone"}
	call := func(method, path, cookie, tok, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader("[]"))
		r.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "qook", Value: cookie})
		}
		r.Header.Set("X-Qook", tok)
		w := httptest.NewRecorder()
		s.serve(w, r)
		return w
	}
	if w := call("GET", "/?code=abc", "", "", s.host); w.Code != 303 || !strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatal("pairing", w.Code)
	}
	if call("GET", "/", "", "", s.host).Code != 403 || call("GET", "/", "wrong", "", s.host).Code != 403 || call("GET", "/", "abc", "", "evil.example").Code != 403 {
		t.Fatal("opened without the code")
	}
	if call("GET", "/api/state", "abc", "phone", s.host).Code != 200 {
		t.Fatal("state")
	}
	if call("GET", "/api/state", "abc", token, s.host).Code != 403 {
		t.Fatal("accepted the host token")
	}
	for _, path := range []string{"/api/project", "/api/load", "/api/shutdown", "/api/features", "/api/tool", "/api/tools", "/v1/models"} {
		if code := call("POST", path, "abc", "phone", s.host).Code; code != 404 {
			t.Fatal(path, code)
		}
	}
}

func TestWebSearch(t *testing.T) {
	searx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("format") != "json" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"results":[{"title":"<b>One</b>","url":"https://example.com","content":"first"}]}`))
	}))
	defer searx.Close()
	got, err := webSearch(t.Context(), features{SearchURL: searx.URL}, "q")
	if err != nil || got != "1. One\nhttps://example.com\nfirst" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestPromptSizeCountsToolsAndPictures(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/apply-template" {
			json.NewEncoder(w).Encode(map[string]string{"prompt": string(b)})
			return
		}
		var q struct{ Content string }
		json.Unmarshal(b, &q)
		json.NewEncoder(w).Encode(map[string]any{"tokens": make([]int, len(q.Content))})
	}))
	defer engine.Close()
	old := endpoint
	endpoint = engine.URL
	defer func() { endpoint = old }()

	plain, err := promptSize(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	withTool, _ := promptSize(context.Background(), []Message{{Role: "user", Content: "hi"}}, []any{"a tool description"})
	withImage, _ := promptSize(context.Background(), []Message{{Role: "user", Content: "hi", Images: []string{strings.Repeat("x", 9000)}}}, nil)
	if withTool <= plain || withImage != plain+imageTokens {
		t.Fatalf("plain %d, tool %d, image %d", plain, withTool, withImage)
	}
}
