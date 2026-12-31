package main

import (
	"net/http"
	"os"
	"sync"
	"time"
)

// Every open page holds one request here. Unlike a timer heartbeat, an open
// connection is not throttled in background tabs.
type presenceTracker struct {
	mu       sync.Mutex
	open     int
	autoExit bool
	timer    *time.Timer
}

var presence presenceTracker

// Long enough for a reload to reconnect.
var exitGrace = 10 * time.Second

func requestQuit() {
	select {
	case quit <- os.Interrupt:
	default:
	}
}

func (p *presenceTracker) join(autoExit bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.open++
	p.autoExit = autoExit
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

func (p *presenceTracker) leave() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.open--
	if p.open > 0 || !p.autoExit {
		return
	}
	p.timer = time.AfterFunc(exitGrace, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.open == 0 && p.autoExit {
			requestQuit()
		}
	})
}

func (p *presenceTracker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if r.Method != "GET" || !ok {
		w.WriteHeader(405)
		return
	}
	p.join(r.URL.Query().Get("exit") == "1")
	defer p.leave()
	w.WriteHeader(200)
	f.Flush()
	<-r.Context().Done()
}
