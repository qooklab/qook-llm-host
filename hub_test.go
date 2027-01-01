package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChineseModels(t *testing.T) {
	for _, name := range []string{"Qwen/Qwen3-4B-GGUF", "bartowski/Qwen2.5-Coder-GGUF", "unsloth/DeepSeek-R1", "THUDM/glm-4", "someone/Yi-1.5-GGUF", "qwen3"} {
		if !fromChina(name) {
			t.Error("kept", name)
		}
	}
	for _, name := range []string{"google/gemma-3-4b", "meta-llama/Llama-3", "LGAI-EXAONE/EXAONE-4.0", "mistralai/Devstral", "someone/tiny-yield-model"} {
		if fromChina(name) {
			t.Error("left out", name)
		}
	}
}

func TestHubDownload(t *testing.T) {
	content := bytes.Repeat([]byte("GGUF model "), 5000)
	sum := fmt.Sprintf("%x", sha256.Sum256(content))
	var ranges []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := func(name, hash string) map[string]any {
			return map[string]any{"rfilename": name, "lfs": map[string]any{"sha256": hash, "size": len(content)}}
		}
		model := map[string]any{"id": "good/tiny-GGUF", "author": "good", "sha": "abc", "tags": []string{"base_model:quantized:google/tiny", "license:gemma"},
			"gguf":     map[string]any{"architecture": "gemma3", "context_length": 8192},
			"siblings": []any{file("tiny-Q4_K_M.gguf", sum), file("bad-Q4_K_M.gguf", strings.Repeat("0", 64)), file("part-00001-of-00002.gguf", sum), file("sub/x.gguf", sum)}}
		switch {
		case r.URL.Path == "/api/models":
			json.NewEncoder(w).Encode([]any{model, map[string]any{"id": "other/Qwen3-GGUF"}})
		case r.URL.Path == "/api/models/good/tiny-GGUF":
			json.NewEncoder(w).Encode(model)
		case strings.HasPrefix(r.URL.Path, "/good/tiny-GGUF/resolve/abc/"):
			ranges = append(ranges, r.Header.Get("Range"))
			http.ServeContent(w, r, "m", time.Time{}, bytes.NewReader(content))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	oldBase := hubBase
	hubBase = server.URL
	defer func() { hubBase = oldBase }()
	t.Chdir(t.TempDir())
	ctx := context.Background()

	found, err := hubSearch(ctx, "tiny", false)
	if err != nil || len(found.(map[string]any)["models"].([]hubModel)) != 1 || found.(map[string]any)["hidden"] != 1 {
		t.Fatal(err, found)
	}
	m, err := hubFiles(ctx, "good/tiny-GGUF", false)
	if err != nil || len(m.Files) != 2 || m.Files[0].Quant != "Q4_K_M" || m.Developer != "google" || m.Country != "미국" || m.License != "gemma" || !m.NoChat {
		t.Fatal(err, m)
	}
	wait := func() download {
		for range 300 {
			hub.Lock()
			job := hub.job
			hub.Unlock()
			if job.State != "downloading" && job.State != "verifying" {
				return job
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("download did not finish")
		return download{}
	}
	// Half a file from before is continued, not fetched again.
	os.MkdirAll("models", 0700)
	os.WriteFile(partFile("tiny-Q4_K_M.gguf"), content[:1000], 0600)
	if err := startDownload(ctx, "good/tiny-GGUF", "tiny-Q4_K_M.gguf", false); err != nil {
		t.Fatal(err)
	}
	if job := wait(); job.State != "done" {
		t.Fatal(job)
	}
	got, _ := os.ReadFile(filepath.Join("models", "tiny-Q4_K_M.gguf"))
	if !bytes.Equal(got, content) || ranges[0] != "bytes=1000-" {
		t.Error("resume", len(got), ranges)
	}
	if startDownload(ctx, "good/tiny-GGUF", "tiny-Q4_K_M.gguf", false) == nil {
		t.Error("overwrote an installed file")
	}
	if err := startDownload(ctx, "good/tiny-GGUF", "bad-Q4_K_M.gguf", false); err != nil {
		t.Fatal(err)
	}
	if job := wait(); job.State != "error" {
		t.Error("wrong hash accepted", job)
	}
	if left, _ := filepath.Glob("models/bad*"); len(left) != 0 {
		t.Error("bad file kept", left)
	}
	os.WriteFile(partFile("tiny-Q5_K_M.gguf"), content[:10], 0600)
	os.WriteFile(partFile("tiny-Q5_K_M.gguf")+".json", []byte(`{"file":"tiny-Q5_K_M.gguf","size":100}`), 0600)
	if list := hubStatus(); len(list) < 1 || list[len(list)-1].State != "paused" || list[len(list)-1].Done != 10 {
		t.Error("partial not listed", list)
	}
	if err := cancelDownload("tiny-Q5_K_M.gguf"); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob("models/*Q5*"); len(left) != 0 {
		t.Error("cancel kept", left)
	}
	old := cfg.Model
	defer func() { cfg.Model = old }()
	cfg.Model = "tiny-Q4_K_M.gguf"
	if removeModel(cfg.Model) == nil {
		t.Error("deleted the model in use")
	}
	cfg.Model = ""
	if removeModel("../x.gguf") == nil || removeModel("tiny-Q4_K_M.gguf") != nil {
		t.Error("delete")
	}
}
