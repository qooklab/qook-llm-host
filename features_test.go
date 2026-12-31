package main

import (
	"context"
	"os"
	"testing"
)

func TestStartConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	os.Mkdir("models", 0700)
	os.WriteFile("models/big.gguf", nil, 0600)
	os.WriteFile("models/Qwen3-0.6B-Q8_0.gguf", nil, 0600)
	installed := models()
	if c, kept := startConfig([]byte(`{"Model":"big.gguf","Context":16384,"Temperature":1}`), installed); !kept || c.Context != 16384 {
		t.Fatal("saved settings ignored", c)
	}
	c, kept := startConfig([]byte(`{"Model":"gone.gguf","Context":2048,"Temperature":1}`), installed)
	if kept || c != (Config{"Qwen3-0.6B-Q8_0.gguf", 2048, 1}) {
		t.Fatal("no fallback for a deleted model", c)
	}
	if c, _ := startConfig([]byte(`broken`), installed); c.Model != "Qwen3-0.6B-Q8_0.gguf" || !valid(c) {
		t.Fatal("broken settings", c)
	}
	if c, _ := startConfig(nil, nil); c.Model != "" {
		t.Fatal("model without files", c)
	}
}

func TestDiscreteGPU(t *testing.T) {
	out := "  Vulkan0: Intel(R) UHD Graphics 770 (16000 MiB, 15000 MiB free)\n  Vulkan1: NVIDIA GeForce RTX 4060 Ti (8188 MiB, 5400 MiB free)\n"
	if id, name := chooseGPU(out); id != "Vulkan1" || name != "NVIDIA GeForce RTX 4060 Ti" {
		t.Fatal(id, name)
	}
	if id, _ := chooseGPU("  Vulkan0: Intel(R) Arc(TM) Graphics (1 MiB, 1 MiB free)\n"); id != "Vulkan0" {
		t.Fatal("only integrated graphics must still be used")
	}
}

func TestResumeAndDelete(t *testing.T) {
	old := rememberFile
	rememberFile = t.TempDir() + "/project.json"
	defer func() { rememberFile = old }()
	ctx, folder, p := context.Background(), t.TempDir(), new(workspace)
	key, err := remember(folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.dispatch(ctx, projectRequest{Action: "resume", Code: "wrong"}, ""); err == nil {
		t.Fatal("resumed with a wrong key")
	}
	v, err := p.dispatch(ctx, projectRequest{Action: "resume", Code: key}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if p.root != nil {
			p.root.Close()
		}
	}()
	session := v.(map[string]string)
	if session["resume"] == "" || session["resume"] == key {
		t.Fatal("key was not renewed")
	}
	if _, err := saveSources(p.root, []change{{Path: "new.py", Text: "x"}}); err != nil {
		t.Fatal(err)
	}
	f, _ := readSource(p.root, "new.py")
	del := func(version string) error {
		_, err := p.dispatch(ctx, projectRequest{Action: "delete", Files: []change{{Path: "new.py", Version: version}}}, session["key"])
		return err
	}
	if del("") == nil || del("stale") == nil {
		t.Fatal("deleted without a matching version")
	}
	if err := del(f.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := p.dispatch(ctx, projectRequest{Action: "close"}, session["key"]); err != nil {
		t.Fatal(err)
	}
	if _, err := recall(session["resume"]); err == nil {
		t.Fatal("disconnect kept the folder")
	}
}
