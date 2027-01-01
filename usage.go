package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type GPUReading struct {
	Name                 string
	Percent, Used, Total int
	Temp, Power          *float64 // nil where the driver does not tell
}

var gpuReading atomic.Pointer[GPUReading]

func parseGPU(line string) *GPUReading {
	f := strings.Split(strings.Split(line, "\n")[0], ",")
	if len(f) < 4 {
		return nil
	}
	val := func(i int) (int, error) { return strconv.Atoi(strings.TrimSpace(f[i])) }
	p, a := val(1)
	u, b := val(2)
	t, c := val(3)
	if a != nil || b != nil || c != nil || t <= 0 {
		return nil
	}
	sensor := func(i int) *float64 {
		if i < len(f) {
			if v, err := strconv.ParseFloat(strings.TrimSpace(f[i]), 64); err == nil {
				return &v
			}
		}
		return nil
	}
	return &GPUReading{strings.TrimSpace(f[0]), p, u, t, sensor(4), sensor(5)}
}
func monitor() {
	path, e := exec.LookPath("nvidia-smi")
	if e != nil {
		return
	}
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		cmd := exec.CommandContext(ctx, path, "--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw", "--format=csv,noheader,nounits")
		hideWindow(cmd)
		b, e := cmd.Output()
		cancel()
		if e == nil {
			gpuReading.Store(parseGPU(string(b)))
		} else {
			gpuReading.Store(nil)
		}
		time.Sleep(1500 * time.Millisecond)
	}
}
func engineJSON(ctx context.Context, path string, input, output any) error {
	b, e := json.Marshal(input)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s %d", path, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(output)
}

// The template shows only a marker for a picture, so each one is added by a
// generous estimate. Gemma 3 uses 256 tokens.
const imageTokens = 300

// promptSize counts the text of the messages and tool descriptions as the
// template renders them, plus the pictures.
func promptSize(ctx context.Context, m []Message, tools []any) (int, error) {
	text, images := make([]Message, len(m)), 0
	for i, one := range m {
		text[i] = Message{Role: one.Role, Content: one.Content}
		images += len(one.Images)
	}
	body := map[string]any{"messages": text, "add_generation_prompt": true}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	var rendered struct{ Prompt string }
	if e := engineJSON(ctx, "/apply-template", body, &rendered); e != nil {
		return 0, e
	}
	if rendered.Prompt == "" {
		return 0, errors.New("no template")
	}
	var result struct{ Tokens []int }
	if e := engineJSON(ctx, "/tokenize", map[string]any{"content": rendered.Prompt, "add_special": true, "parse_special": true}, &result); e != nil {
		return 0, e
	}
	if len(result.Tokens) == 0 {
		return 0, errors.New("no tokens")
	}
	return len(result.Tokens) + images*imageTokens, nil
}

// Drop whole oldest pairs, leaving room for a response and template differences.
func fit(m []Message, limit, maxOutput int, count func([]Message) (int, error)) (int, int, error) {
	const margin = 32
	n, e := count(m)
	if e != nil {
		return 0, 0, e
	}
	reserve := min(2048, limit/4)
	if n <= limit-margin-reserve {
		return 0, min(maxOutput, limit-margin-n), nil
	}
	lo, hi := 0, len(m)/2
	for lo < hi {
		mid := (lo + hi) / 2
		size, e := count(m[2*mid:])
		if e != nil {
			return 0, 0, e
		}
		if size <= limit-margin-reserve {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	n, e = count(m[2*lo:])
	if e != nil {
		return 0, 0, e
	}
	return lo, min(maxOutput, limit-margin-n), nil
}
