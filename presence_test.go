package main

import (
	"testing"
	"time"
)

func TestPresence(t *testing.T) {
	old := exitGrace
	exitGrace = 20 * time.Millisecond
	defer func() { exitGrace = old }()
	quitted := func() bool {
		select {
		case <-quit:
			return true
		case <-time.After(200 * time.Millisecond):
			return false
		}
	}
	p := new(presenceTracker)
	p.join(false)
	p.leave()
	if quitted() {
		t.Fatal("quit while auto exit is off")
	}
	p.join(true)
	p.join(true)
	p.leave()
	if quitted() {
		t.Fatal("quit while a page is open")
	}
	p.leave()
	p.join(true) // reload
	if quitted() {
		t.Fatal("quit during reload")
	}
	p.leave()
	if !quitted() {
		t.Fatal("no quit after last page closed")
	}
}
