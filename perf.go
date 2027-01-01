package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Performance Monitor: what the machine is doing and how fast the last answers
// came. Kept in memory only. A value that cannot be read stays empty; nothing is
// estimated.
type perfSample struct {
	When      string   `json:"when"`
	CPU       *float64 `json:"cpuPercent"`
	CPUTemp   *float64 `json:"cpuTempC"`
	RAMUsed   uint64   `json:"ramUsedMiB"`
	RAMTotal  uint64   `json:"ramTotalMiB"`
	GPU       *int     `json:"gpuPercent"`
	VRAMUsed  *int     `json:"vramUsedMiB"`
	VRAMTotal *int     `json:"vramTotalMiB"`
	GPUTemp   *float64 `json:"gpuTempC"`
	GPUPower  *float64 `json:"gpuPowerW"`
}

// perfAnswer holds the numbers of one answer and none of its words.
type perfAnswer struct {
	When         string  `json:"when"`
	Model        string  `json:"model"`
	FirstTokenMs float64 `json:"firstTokenMs"`
	PromptTokens int     `json:"promptTokens"`
	PromptSpeed  float64 `json:"promptPerSecond"`
	OutputTokens int     `json:"outputTokens"`
	OutputSpeed  float64 `json:"outputPerSecond"`
}

const (
	perfEvery   = 2 * time.Second
	perfSamples = 450 // 15 minutes
	perfAnswers = 100
)

var perf struct {
	sync.Mutex
	samples []perfSample
	answers []perfAnswer
}

func keep[T any](list []T, item T, limit int) []T {
	list = append(list, item)
	if len(list) > limit {
		list = slices.Delete(list, 0, len(list)-limit)
	}
	return list
}

// cpuShare is the busy part of the time that passed between two readings.
func cpuShare(busy, total, lastBusy, lastTotal uint64) *float64 {
	if total <= lastTotal || busy < lastBusy || lastTotal == 0 {
		return nil
	}
	p := min(100, 100*float64(busy-lastBusy)/float64(total-lastTotal))
	return &p
}

func takeSample(cpu *float64) perfSample {
	ram := ramMiB()
	s := perfSample{When: time.Now().Format("2006-01-02 15:04:05"), CPU: cpu, CPUTemp: cpuTempC(), RAMUsed: ram[0], RAMTotal: ram[1]}
	if g := gpuReading.Load(); g != nil {
		s.GPU, s.VRAMUsed, s.VRAMTotal, s.GPUTemp, s.GPUPower = &g.Percent, &g.Used, &g.Total, g.Temp, g.Power
	}
	return s
}

func watchPerf() {
	var lastBusy, lastTotal uint64
	for range time.Tick(perfEvery) {
		busy, total := cpuTimes()
		s := takeSample(cpuShare(busy, total, lastBusy, lastTotal))
		lastBusy, lastTotal = busy, total
		perf.Lock()
		perf.samples = keep(perf.samples, s, perfSamples)
		perf.Unlock()
	}
}

// answerTap watches a streamed answer on its way to the page.
type answerTap struct {
	sampler
	rest []byte
}

func (t *answerTap) Write(p []byte) (int, error) {
	t.rest = append(t.rest, p...)
	for {
		i := slices.Index(t.rest, '\n')
		if i < 0 {
			break
		}
		t.line(strings.TrimSuffix(string(t.rest[:i]), "\r"))
		t.rest = t.rest[i+1:]
	}
	// Timings arrive on short lines; an endless one is not worth holding.
	if len(t.rest) > 1<<20 {
		t.rest = nil
	}
	return len(p), nil
}

func (t *answerTap) record(model string) {
	s := t.benchSample
	// A stopped answer has no timings, so there is nothing to keep.
	if s.outputTokens == 0 {
		return
	}
	perf.Lock()
	defer perf.Unlock()
	perf.answers = keep(perf.answers, perfAnswer{time.Now().Format("2006-01-02 15:04:05"), model, s.first, s.promptTokens, s.promptSpeed, s.outputTokens, s.outputSpeed}, perfAnswers)
}

func perfAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		w.WriteHeader(404)
		return
	}
	perf.Lock()
	v := map[string]any{"samples": slices.Clone(perf.samples), "answers": slices.Clone(perf.answers), "everySeconds": perfEvery.Seconds()}
	perf.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
