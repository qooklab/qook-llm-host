package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGrade(t *testing.T) {
	for _, c := range []struct {
		kind, want, reply, verdict string
		form                       any
	}{
		{"number", "391", "391", "correct", true},
		{"number", "391", "391.", "correct", true},
		{"number", "10200", "할인가는 10,200원입니다", "correct", false},
		{"number", "391", "17 × 23 = 400", "wrong", false},
		{"number", "391", "모르겠습니다", "format", false},
		{"exact", "서울", "서울.", "correct", true},
		{"exact", "서울", "수도는 서울입니다", "correct", false},
		{"exact", "서울", "부산", "wrong", false},
		{"exact", "서울", "  ", "format", false},
		{"contains", "Seoul", "It is SEOUL.", "correct", nil},
		{"contains", "Seoul", "Busan", "wrong", nil},
		{"free", "", "무엇이든", "free", nil},
	} {
		verdict, form := grade(evalItem{"q", c.want, c.kind}, c.reply)
		var got any
		if form != nil {
			got = *form
		}
		if verdict != c.verdict || got != c.form {
			t.Error(c, verdict, got)
		}
	}
}

func TestItemsAndQuant(t *testing.T) {
	// Printed by the b13863 build, then the older shape.
	for _, out := range []string{"version: 1.2.0-dev (build 13863, commit 13deddeab)\r\nbuilt with Clang", "version: 4000 (abc123)\n"} {
		if m := engineVersionPattern.FindStringSubmatch(out); m == nil || strings.ContainsAny(m[1], "\r\n") || !strings.Contains(m[1], "(") {
			t.Error(out, m)
		}
	}
	if checkItems(nil) == nil || checkItems([]evalItem{{"q", "열", "number"}}) == nil || checkItems([]evalItem{{"q", "", "exact"}}) == nil {
		t.Error("accepted an unusable item")
	}
	if err := checkItems([]evalItem{{"q", "-2.5", "number"}, {"q", "", "free"}}); err != nil {
		t.Error(err)
	}
	for name, want := range map[string]string{"gemma-3-1b-it-Q4_K_M.gguf": "Q4_K_M", "a-q8_0.gguf": "Q8_0", "x.Q5_K_S.gguf": "Q5_K_S", "plain.gguf": ""} {
		if got := quantOf(name); got != want {
			t.Error(name, got)
		}
	}
}

func evalFixture(t *testing.T) {
	t.Chdir(t.TempDir())
	os.MkdirAll("config", 0700)
	os.MkdirAll("models", 0700)
	os.WriteFile("models/a-Q4_K_M.gguf", []byte("weights"), 0600)
	ask, load, again, was, wasCfg := evalAsk, evalLoad, restart, state, cfg
	t.Cleanup(func() { evalAsk, evalLoad, restart, state, cfg = ask, load, again, was, wasCfg })
	evalLoad = func(Config) string { return "CPU" }
}

// waitIdle waits for the engine to be handed back.
func waitIdle(t *testing.T) {
	for range 500 {
		lock.Lock()
		s := state
		lock.Unlock()
		if s != measuringState {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the engine was not given back")
}

func TestExperimentRecordAndRestore(t *testing.T) {
	evalFixture(t)
	before := Config{Model: "before.gguf", Context: 8192, Temperature: 0.7}
	cfg, state = before, "준비"
	restored := Config{}
	restart = func(c Config) string { restored = c; return "CPU" }
	evalAsk = func(_ context.Context, q string, temperature float64, _ int) (benchSample, error) {
		switch q {
		case "cut":
			return benchSample{text: "39", finish: "length"}, nil
		case "broken":
			return benchSample{}, errors.New("no answer")
		}
		return benchSample{text: "391", finish: "stop", first: 100, outputSpeed: 20}, nil
	}
	q := evalRequest{Model: "a-Q4_K_M.gguf", Context: 4096, Temperature: 0.2, Runs: 3, SetName: "s",
		Items: []evalItem{{"17*23", "391", "number"}, {"cut", "391", "number"}, {"broken", "1", "number"}}}
	if err := startExperiment(q); err != nil {
		t.Fatal(err)
	}
	waitIdle(t)
	list := experiments()
	if len(list) != 1 {
		t.Fatal(list)
	}
	e := list[0]
	if len(e.Answers) != 9 || e.Answers[0].Verdict != "correct" || e.Answers[1].Verdict != "failed" || e.Answers[2].Verdict != "failed" {
		t.Error(e.Answers)
	}
	if e.Quant != "Q4_K_M" || e.ModelBytes != 7 || len(e.ModelSHA256) != 64 || e.SetVersion != setVersion(q.Items) || e.Host == "" || e.OutputSpeed != 20 {
		t.Error(e)
	}
	if restored != before || cfg != before || state != "준비" {
		t.Error("not restored", restored, cfg, state)
	}
}

func TestExperimentCancel(t *testing.T) {
	evalFixture(t)
	before := Config{Model: "before.gguf", Context: 8192, Temperature: 0.7}
	cfg, state = before, "준비"
	restored := Config{}
	restart = func(c Config) string { restored = c; return "CPU" }
	evalAsk = func(ctx context.Context, q string, _ float64, _ int) (benchSample, error) {
		if q == "Hi" {
			return benchSample{}, nil
		}
		<-ctx.Done()
		return benchSample{}, ctx.Err()
	}
	if err := startExperiment(evalRequest{Model: "a-Q4_K_M.gguf", Context: 4096, Runs: 1, Items: []evalItem{{"q", "", "free"}}}); err != nil {
		t.Fatal(err)
	}
	if startExperiment(evalRequest{Model: "a-Q4_K_M.gguf", Context: 4096, Runs: 1, Items: []evalItem{{"q", "", "free"}}}) == nil {
		t.Error("two at once")
	}
	cancelBench()
	waitIdle(t)
	if len(experiments()) != 0 || restored != before || state != "준비" {
		t.Error(experiments(), restored, state)
	}
}

func TestImportIsOnlyStored(t *testing.T) {
	evalFixture(t)
	e := experiment{ID: "x1", Model: "other.gguf", Items: []evalItem{{"q", "1", "number"}}, Answers: []evalAnswer{{Item: 0, Verdict: "correct"}}}
	for _, want := range []int{1, 0} {
		if n, err := importExperiments([]experiment{e}); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	if !experiments()[0].Imported || cfg.Model != "" {
		t.Error("import changed something else")
	}
	e.ID, e.Answers[0].Item = "x2", 5
	if _, err := importExperiments([]experiment{e}); err == nil {
		t.Error("accepted a broken file")
	}
}

func TestHostIdentity(t *testing.T) {
	t.Chdir(t.TempDir())
	os.MkdirAll("config", 0700)
	first := thisHost()
	if !validHostID(first.ID) || thisHost().ID != first.ID {
		t.Fatal(first)
	}
	if setHostName("  "+strings.Repeat("가", 40)) != nil || len([]rune(thisHost().Name)) != 30 {
		t.Error(thisHost().Name)
	}
	// A folder copied to another machine is another host.
	copied := thisHost()
	copied.Machine = "elsewhere"
	writeJSON(hostFile, copied)
	if thisHost().ID == first.ID {
		t.Error("kept the ID of another machine")
	}
}
