package main

import (
	"testing"
	"time"
)

func TestCPUShare(t *testing.T) {
	if p := cpuShare(150, 300, 100, 200); p == nil || *p != 50 {
		t.Error("share", p)
	}
	if cpuShare(5, 10, 0, 0) != nil || cpuShare(5, 10, 5, 10) != nil {
		t.Error("made up a reading")
	}
}

func TestGPUSensors(t *testing.T) {
	g := parseGPU("GPU, 5, 100, 8192, 41, 22.50\n")
	if g == nil || g.Temp == nil || *g.Temp != 41 || g.Power == nil || *g.Power != 22.5 {
		t.Fatal(g)
	}
	g = parseGPU("GPU, 5, 100, 8192, [N/A], [N/A]")
	if g == nil || g.Temp != nil || g.Power != nil {
		t.Fatal("unreadable sensor", g)
	}
}

func TestAnswerTap(t *testing.T) {
	perf.answers = nil
	tap := &answerTap{sampler: sampler{since: time.Now().Add(-time.Second)}}
	// The stream arrives in pieces that do not follow its lines.
	stream := "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\r\n\r\ndata: {\"choices\":[],\"timings\":{\"prompt_n\":7,\"predicted_n\":3,\"predicted_per_second\":30}}\n"
	for i := 0; i < len(stream); i += 5 {
		tap.Write([]byte(stream[i:min(i+5, len(stream))]))
	}
	tap.record("m.gguf")
	(&answerTap{}).record("stopped.gguf")
	if len(perf.answers) != 1 || perf.answers[0].OutputTokens != 3 || perf.answers[0].FirstTokenMs < 999 {
		t.Fatal(perf.answers)
	}
	perf.answers = nil
	if len(keep([]int{1, 2, 3}, 4, 2)) != 2 {
		t.Error("cap")
	}
}
