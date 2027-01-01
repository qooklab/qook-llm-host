package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestBenchSample(t *testing.T) {
	stream := `data: {"choices":[{"delta":{"role":"assistant","content":null}}]}

data: {"choices":[{"delta":{"content":"Hi"}}]}

data: {"choices":[],"timings":{"prompt_n":200,"prompt_per_second":900.5,"predicted_n":128,"predicted_per_second":42}}

data: [DONE]
`
	s, err := readSample(strings.NewReader(stream), time.Now().Add(-time.Second))
	if err != nil || s.first < 999 || s.promptTokens != 200 || s.outputTokens != 128 || s.outputSpeed != 42 {
		t.Fatal(s, err)
	}
	if _, err := readSample(strings.NewReader("data: [DONE]\n"), time.Now()); err == nil {
		t.Error("made up a result")
	}
	r := summarize([]benchSample{{outputSpeed: 10, first: 300}, {outputSpeed: 90, first: 100}, {outputSpeed: 20, first: 200}})
	if r.OutputSpeed != 20 || r.FirstTokenMs != 200 || r.Runs != 3 {
		t.Error("median", r)
	}
}

func TestBenchHistoryAndStart(t *testing.T) {
	t.Chdir(t.TempDir())
	os.MkdirAll("config", 0700)
	if len(benchHistory()) != 0 {
		t.Fatal("history")
	}
	for range 205 {
		if err := saveBench(benchResult{Model: "a.gguf"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(benchHistory()) != 200 {
		t.Error("history not capped")
	}
	if startBench([]string{"../x.gguf"}) == nil || state == measuringState {
		t.Error("measured a file that is not installed")
	}
}
