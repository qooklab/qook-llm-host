package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func queueFixture(t *testing.T) {
	t.Chdir(t.TempDir())
	os.MkdirAll("config", 0700)
	was, wasCfg, limit := state, cfg, queueWait
	state, cfg = "생성 중", Config{Model: "a.gguf", Context: 2048}
	t.Cleanup(func() { state, cfg, queueWait, queue = was, wasCfg, limit, nil })
}

// wait runs waitTurn the way a handler does.
func wait(ctx context.Context, id string) chan string {
	done := make(chan string, 1)
	go func() {
		lock.Lock()
		defer lock.Unlock()
		why := waitTurn(ctx, id)
		// The caller takes the engine before letting go of the lock.
		if why == "" {
			state = "생성 중"
		}
		done <- why
	}()
	return done
}

func set(change func()) {
	lock.Lock()
	defer lock.Unlock()
	change()
}

// queued waits until this many requests are in line.
func queued(t *testing.T, n int) {
	for range 300 {
		lock.Lock()
		got := len(queue)
		lock.Unlock()
		if got == n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never queued", n)
}

func TestQueueOrderAndCancel(t *testing.T) {
	queueFixture(t)
	first := wait(context.Background(), "one")
	queued(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	second := wait(ctx, "two")
	queued(t, 2)
	third := wait(context.Background(), "three")
	queued(t, 3)
	cancel()
	if got := <-second; got != "cancelled" {
		t.Fatal(got)
	}
	set(func() { state = "준비" })
	if got := <-first; got != "" {
		t.Fatal(got)
	}
	select {
	case got := <-third:
		t.Fatal("ran while the engine was taken", got)
	case <-time.After(250 * time.Millisecond):
	}
	// A new request does not jump the line.
	set(func() {
		state = "준비"
		if busyReason() != "busy" {
			t.Error(busyReason())
		}
	})
	if got := <-third; got != "" {
		t.Fatal(got)
	}
	queued(t, 0)
}

func TestQueueExpiryLimitAndModelChange(t *testing.T) {
	queueFixture(t)
	queueWait = 150 * time.Millisecond
	if got := <-wait(context.Background(), "x"); got != "expired" {
		t.Fatal(got)
	}
	queueWait = time.Minute
	changed := wait(context.Background(), "y")
	queued(t, 1)
	set(func() { cfg.Model, state = "b.gguf", "준비" })
	if got := <-changed; got != "model_changed" {
		t.Error("ran on another model", got)
	}
	set(func() {
		state = "생성 중"
		for range queueLimit {
			queue = append(queue, &ticket{})
		}
		if got := waitTurn(context.Background(), "z"); got != "queue_full" {
			t.Error(got)
		}
		queue = nil
	})
}

func TestAPIReasonsAndLog(t *testing.T) {
	queueFixture(t)
	call := func(key string) (int, string, bool) {
		r := httptest.NewRequest("POST", "http://"+addr+"/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"secret words"}]}`))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		openAPI(w, r)
		var e struct {
			Error struct {
				Code      string
				Retryable bool
			}
		}
		json.Unmarshal(w.Body.Bytes(), &e)
		return w.Code, e.Error.Code, e.Error.Retryable
	}
	if status, code, _ := call("k"); status != 401 || code != "api_off" {
		t.Error(status, code)
	}
	saveFeatures(features{APIKey: "k"})
	if status, code, _ := call("nope"); status != 401 || code != "auth" {
		t.Error(status, code)
	}
	if status, code, again := call("k"); status != http.StatusServiceUnavailable || code != "busy" || !again {
		t.Error(status, code, again)
	}
	set(func() { state = "대기" })
	if _, code, again := call("k"); code != "no_model" || again {
		t.Error(code, again)
	}
	kept, _ := json.Marshal(recentRequests())
	if !strings.Contains(string(kept), "no_model") || strings.Contains(string(kept), "secret") || strings.Contains(string(kept), "nope") {
		t.Error(string(kept))
	}
}
