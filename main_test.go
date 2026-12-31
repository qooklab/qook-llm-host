package main

import (
	"net/http/httptest"
	"testing"
)

func TestGuards(t *testing.T) {
	for _, tc := range []struct {
		host, origin, key string
		want              int
	}{
		{addr, "", "", 403}, {"example.com", "", token, 403}, {addr, "https://example.com", token, 403}, {addr, "http://" + addr, token, 200},
	} {
		r := httptest.NewRequest("GET", "http://"+tc.host+"/api/state", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-Qook", tc.key)
		w := httptest.NewRecorder()
		api(w, r)
		if w.Code != tc.want {
			t.Errorf("status %d, expected %d", w.Code, tc.want)
		}
	}
}
func TestReject(t *testing.T) {
	for _, c := range []Config{{"../m.gguf", 2048, 0}, {"a", 0, 1}, {"a", 1024, 3}} {
		if valid(c) {
			t.Fatal("invalid configuration accepted")
		}
	}
}

func TestDevices(t *testing.T) {
	if id, _ := chooseGPU("  Vulkan0: llvmpipe (LLVM 20)\n"); id != "" {
		t.Fatal("software device selected")
	}
	id, name := chooseGPU("Available devices:\n  Vulkan0: NVIDIA GeForce RTX 4060 Ti (8188 MiB, 5400 MiB free)")
	if id != "Vulkan0" || name != "NVIDIA GeForce RTX 4060 Ti" {
		t.Fatal(id, name)
	}
	var l engineLog
	l.Write([]byte("offloaded 0/29 layers to GPU\n"))
	if l.gpu.Load() {
		t.Fatal("zero layers")
	}
	l.Write([]byte("offloaded 29/29 lay"))
	l.Write([]byte("ers to GPU\n"))
	if !l.gpu.Load() {
		t.Fatal("missed offload")
	}
	t.Setenv("QOOK_CPU_ONLY", "1")
	if id, _ := detectGPU(); id != "" {
		t.Fatal("CPU override")
	}
}

func TestBudget(t *testing.T) {
	for _, v := range []struct{ messages, skip int }{{11, 0}, {15, 2}, {1, 0}} {
		n, b, e := fit(make([]Message, v.messages), 8192, 2048, func(m []Message) (int, error) { return len(m) * 550, nil })
		if n != v.skip || b != 2048 || e != nil {
			t.Fatal(n, b, e)
		}
	}
	_, b, _ := fit(make([]Message, 1), 2048, 2048, func(m []Message) (int, error) { return 2040, nil })
	if b >= 64 {
		t.Fatal("oversize")
	}
	g := parseGPU("NVIDIA GPU, 45, 6000, 8192")
	if g == nil || g.Percent != 45 || parseGPU("GPU, N/A, 3, 4") != nil {
		t.Fatal(g)
	}
}
