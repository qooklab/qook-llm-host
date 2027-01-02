package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"
)

// The chat screen, a phone and the local API share one engine. A request that
// finds it taken is told why; one that asks to wait stands in line. Closing the
// connection leaves the line, a wait expires, and a request is never run by a
// different model from the one it was made for.
const queueLimit = 8

var queueWait = 2 * time.Minute

type ticket struct{ id, model string }

// queue is guarded by lock, like the state it waits for.
var queue []*ticket

// refusals are the reasons given to a request that cannot run now.
var refusals = map[string]struct {
	message   string
	retryable bool
}{
	"busy":          {"다른 요청을 처리하고 있습니다", true},
	"loading":       {"모델을 불러오고 있습니다", true},
	"measuring":     {"속도 측정이나 품질 평가를 하고 있습니다", true},
	"no_model":      {"불러온 모델이 없습니다", false},
	"queue_full":    {"대기 중인 요청이 너무 많습니다", true},
	"expired":       {"기다리는 시간이 지났습니다", true},
	"model_changed": {"기다리는 동안 모델이 바뀌어 실행하지 않았습니다", true},
	"cancelled":     {"대기를 취소했습니다", true},
	"api_off":       {"API가 꺼져 있습니다", false},
	"auth":          {"API 키가 올바르지 않습니다", false},
}

// busyReason says why a request cannot start now, or "" when it can.
func busyReason() string {
	switch {
	case state == "생성 중" || state == "준비" && len(queue) > 0:
		return "busy"
	case state == "로딩":
		return "loading"
	case state == measuringState:
		return "measuring"
	case state != "준비":
		return "no_model"
	}
	return ""
}

// waitTurn is called and returns with lock held. "" means the engine is free and
// the caller is next.
func waitTurn(ctx context.Context, id string) string {
	if len(queue) >= queueLimit {
		return "queue_full"
	}
	me := &ticket{id, cfg.Model}
	queue = append(queue, me)
	defer func() {
		queue = slices.DeleteFunc(queue, func(t *ticket) bool { return t == me })
	}()
	expires := time.Now().Add(queueWait)
	for {
		switch {
		case ctx.Err() != nil:
			return "cancelled"
		case cfg.Model != me.model || state != "준비" && busyReason() == "no_model":
			return "model_changed"
		case state == "준비" && queue[0] == me:
			return ""
		case time.Now().After(expires):
			return "expired"
		}
		lock.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
		lock.Lock()
	}
}

func queuedIDs() []string {
	ids := []string{}
	for _, t := range queue {
		ids = append(ids, t.id)
	}
	return ids
}

// refuse answers in the shape OpenAI clients read.
func refuse(w http.ResponseWriter, status int, code string) {
	r := refusals[code]
	w.Header().Set("Content-Type", "application/json")
	if r.retryable {
		w.Header().Set("Retry-After", "5")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": r.message, "type": "qook_error", "code": code, "retryable": r.retryable}})
}
