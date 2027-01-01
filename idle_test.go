package main

import (
	"context"
	"testing"
	"time"
)

func TestIdle(t *testing.T) {
	lock.Lock()
	oldState, oldUsed, oldIdle := state, lastUsed, idleMinutes
	lock.Unlock()
	defer func() {
		lock.Lock()
		state, lastUsed, idleMinutes = oldState, oldUsed, oldIdle
		lock.Unlock()
	}()
	if setIdle(7) || !setIdle(5) {
		t.Fatal("choices")
	}
	lock.Lock()
	defer lock.Unlock()
	now := time.Now()
	for _, c := range []struct {
		state   string
		minutes int
		quiet   time.Duration
		want    string
	}{
		{"준비", 5, 4 * time.Minute, "준비"},
		{"준비", 0, time.Hour, "준비"},
		{"생성 중", 5, time.Hour, "생성 중"},
		{"로딩", 5, time.Hour, "로딩"},
		{"준비", 5, 6 * time.Minute, asleep},
	} {
		state, idleMinutes, lastUsed = c.state, c.minutes, now.Add(-c.quiet)
		sleepIfIdle(now)
		if state != c.want {
			t.Error(c, state)
		}
	}
	// Only a sleeping model is loaded by a question.
	state = "오류"
	wake(context.Background())
	if state != "오류" {
		t.Error("woke", state)
	}
}
