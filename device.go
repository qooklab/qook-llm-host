package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

// The same settings file can move between CPU-only and GPU machines.
var device = "대기"
var offload = regexp.MustCompile("offloaded [1-9][0-9]*/[0-9]+ layers to GPU")
var adapter = regexp.MustCompile("(?m)^[[:blank:]]*(Vulkan[0-9]+): ([^\\r\\n]+)")

type engineLog struct {
	partial string
	gpu     atomic.Bool
}

// Keep only a partial line. Never retain raw engine output, prompts or keys.
func (l *engineLog) Write(b []byte) (int, error) {
	s := l.partial + string(b)
	if offload.MatchString(s) {
		l.gpu.Store(true)
	}
	l.partial = s[strings.LastIndexByte(s, '\n')+1:]
	if len(l.partial) > 2048 {
		l.partial = ""
	}
	return len(b), nil
}

func executable(gpu bool) string {
	dir, name := "runtime", "llama-server.exe"
	if runtime.GOOS == "linux" {
		dir = "runtime/linux"
		name = "llama-server"
	}
	if gpu {
		dir = filepath.Join(dir, "vulkan")
	}
	return filepath.Join(dir, name)
}

func engineEnv(binary string) []string {
	env := os.Environ()
	if runtime.GOOS == "linux" {
		dir, _ := filepath.Abs(filepath.Dir(binary))
		env = append(env, "LD_LIBRARY_PATH="+dir)
	}
	return env
}

func chooseGPU(out string) (string, string) {
	for _, m := range adapter.FindAllStringSubmatch(out, -1) {
		name := strings.TrimSpace(strings.Split(m[2], " (")[0])
		low := strings.ToLower(name)
		if strings.Contains(low, "llvmpipe") || strings.Contains(low, "swiftshader") || strings.Contains(low, "lavapipe") || strings.Contains(low, "software") || strings.Contains(low, "microsoft basic") {
			continue
		}
		if name != "" {
			return m[1], name
		}
	}
	return "", ""
}

func detectGPU() (string, string) {
	if os.Getenv("QOOK_CPU_ONLY") == "1" {
		return "", ""
	}
	path := executable(true)
	if _, err := os.Stat(path); err != nil {
		return "", ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--list-devices")
	cmd.Env = engineEnv(path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", ""
	}
	return chooseGPU(string(out))
}

func start(c Config) string {
	if !valid(c) {
		return ""
	}
	if id, name := detectGPU(); id != "" {
		if launch(c, id) {
			return "GPU · " + name
		}
		lock.Lock()
		event("GPU 로딩 또는 오프로딩 확인 실패 · CPU 재시도")
		lock.Unlock()
	}
	if launch(c, "") {
		return "CPU"
	}
	return ""
}
