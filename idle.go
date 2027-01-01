package main

import (
	"context"
	"slices"
	"time"
)

// An idle model is unloaded to give its memory back, and loaded again by the
// next question. Chats and projects live in the page and are not touched.
const asleep = "절전"

// Minutes of quiet before unloading; 0 keeps the model. Both are under lock.
var idleMinutes int
var lastUsed = time.Now()
var idleChoices = []int{0, 5, 10, 30, 60}

func setIdle(minutes int) bool {
	if !slices.Contains(idleChoices, minutes) {
		return false
	}
	lock.Lock()
	defer lock.Unlock()
	idleMinutes, lastUsed = minutes, time.Now()
	return true
}

// sleepIfIdle runs with the lock held.
func sleepIfIdle(now time.Time) {
	if state != "준비" || idleMinutes <= 0 || now.Sub(lastUsed) < time.Duration(idleMinutes)*time.Minute {
		return
	}
	stop()
	state = asleep
	event("유휴 시간 초과 · 모델 내림")
}

func watchIdle() {
	for range time.Tick(10 * time.Second) {
		lock.Lock()
		sleepIfIdle(time.Now())
		lock.Unlock()
	}
}

// wake loads an unloaded model and waits for it. It runs with the lock held,
// which it gives up while waiting.
func wake(ctx context.Context) {
	if state != asleep {
		return
	}
	event("질문이 들어와 모델을 다시 불러옴")
	load(cfg)
	for state == "로딩" && ctx.Err() == nil {
		lock.Unlock()
		time.Sleep(100 * time.Millisecond)
		lock.Lock()
	}
}
