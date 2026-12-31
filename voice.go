package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const voiceModel = "runtime/voice/ggml-small.bin"

var recording = make(chan struct{}, 1)

func whisper() string {
	if runtime.GOOS == "windows" {
		return filepath.Join("runtime", "voice", "Release", "whisper-cli.exe")
	}
	return filepath.Join("runtime", "voice", "whisper-cli")
}
func voiceReady() bool {
	for _, p := range []string{whisper(), voiceModel} {
		if st, e := os.Stat(p); e != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	return true
}
func speech(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Content-Type") != "audio/wav" {
		w.WriteHeader(415)
		return
	}
	if !voiceReady() {
		w.WriteHeader(503)
		return
	}
	select {
	case recording <- struct{}{}:
		defer func() { <-recording }()
	default:
		w.WriteHeader(409)
		return
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 32000*61+44))
	if e != nil || len(b) < 3244 || string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || binary.LittleEndian.Uint32(b[16:]) != 16 || binary.LittleEndian.Uint16(b[20:]) != 1 || binary.LittleEndian.Uint16(b[22:]) != 1 || binary.LittleEndian.Uint32(b[24:]) != 16000 || binary.LittleEndian.Uint16(b[34:]) != 16 || string(b[36:40]) != "data" || int(binary.LittleEndian.Uint32(b[40:])) != len(b)-44 {
		w.WriteHeader(400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, whisper(), "-m", voiceModel, "-l", "ko", "-np", "-ng", "-nt", "-f", "-", "-otxt", "-of", "-")
	hideWindow(cmd)
	cmd.Env = engineEnv(whisper())
	cmd.Stdin = bytes.NewReader(b)
	out, e := cmd.Output()
	if e != nil {
		w.WriteHeader(502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"text": strings.TrimSpace(string(out))})
}
