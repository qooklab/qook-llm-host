package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// What other programs need to know to use this host, and what has asked it
// lately. Neither questions, answers nor keys are kept.
type request struct {
	When   string `json:"when"`
	From   string `json:"from"` // app, phone, api or check
	Kind   string `json:"kind"`
	Result string `json:"result"` // ok, failed or a refusal code
	Millis int64  `json:"ms"`
}

var requests struct {
	sync.Mutex
	list []request
}

func note(from, kind, result string, since time.Time) {
	requests.Lock()
	defer requests.Unlock()
	requests.list = append(requests.list, request{time.Now().Format("15:04:05"), from, kind, result, time.Since(since).Milliseconds()})
	if len(requests.list) > 50 {
		requests.list = requests.list[len(requests.list)-50:]
	}
}

// sender tells a phone on the network from this computer's own screen.
func sender(r *http.Request) string {
	if r.Host != addr {
		return "phone"
	}
	return "app"
}

func recentRequests() []request {
	requests.Lock()
	defer requests.Unlock()
	list := slices.Clone(requests.list)
	slices.Reverse(list)
	return list
}

type checkResult struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// checkAPI calls this host the way another program would, from the server, so
// that pages stay unable to call the API themselves.
func checkAPI(ctx context.Context) []checkResult {
	key := loadFeatures().APIKey
	if key == "" {
		return []checkResult{{"api", false, "api_off"}}
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	call := func(name, method, path string, body any, good func([]byte) bool) checkResult {
		var send io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			send = bytes.NewReader(b)
		}
		req, _ := http.NewRequestWithContext(ctx, method, "http://"+addr+path, send)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-Qook-Check", "1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return checkResult{name, false, "unreachable"}
		}
		defer res.Body.Close()
		got, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if res.StatusCode != 200 {
			var e struct{ Error struct{ Code string } }
			json.Unmarshal(got, &e)
			if e.Error.Code == "" {
				e.Error.Code = res.Status
			}
			return checkResult{name, false, e.Error.Code}
		}
		if !good(got) {
			return checkResult{name, false, "unexpected"}
		}
		return checkResult{name, true, ""}
	}
	ask := func(stream bool) any {
		return map[string]any{"messages": []map[string]string{{"role": "user", "content": "Hi"}}, "max_tokens": 8, "stream": stream}
	}
	return []checkResult{
		call("models", "GET", "/v1/models", nil, func(b []byte) bool { return strings.Contains(string(b), `"data"`) }),
		call("reply", "POST", "/v1/chat/completions", ask(false), func(b []byte) bool { return strings.Contains(string(b), `"choices"`) }),
		call("stream", "POST", "/v1/chat/completions", ask(true), func(b []byte) bool { return strings.Contains(string(b), "data: [DONE]") }),
	}
}

func linkAPI(w http.ResponseWriter, r *http.Request) {
	var q struct{ Action string }
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	v := map[string]any{}
	if q.Action == "check" {
		v["checks"] = checkAPI(r.Context())
	}
	lock.Lock()
	v["state"], v["model"], v["waiting"] = state, cfg.Model, len(queue)
	lock.Unlock()
	v["api"], v["requests"] = loadFeatures().APIKey != "", recentRequests()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
