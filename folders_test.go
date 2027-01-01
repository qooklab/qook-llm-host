package main

import (
	"context"
	"os"
	"testing"
)

func TestSeveralFolders(t *testing.T) {
	old := rememberFile
	rememberFile = t.TempDir() + "/project.json"
	defer func() { rememberFile = old }()
	ctx, all := context.Background(), new(workspaces)
	defer func() {
		for _, p := range all.open {
			p.root.Close()
		}
	}()
	open := func(folder string) map[string]string {
		p, err := all.connect(folder)
		if err != nil {
			t.Fatal(err)
		}
		v, err := all.dispatch(ctx, projectRequest{Action: "pair", Code: p.pair, Remember: true}, "")
		if err != nil {
			t.Fatal(err)
		}
		return v.(map[string]string)
	}
	call := func(action, key string, files ...change) error {
		_, err := all.dispatch(ctx, projectRequest{Action: action, Files: files}, key)
		return err
	}
	a, b := open(t.TempDir()), open(t.TempDir())
	if err := call("save", a["key"], change{Path: "a.py", Text: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a["root"] + "/a.py"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b["root"] + "/a.py"); err == nil {
		t.Fatal("saved into the other folder")
	}
	if call("scan", "") == nil || call("scan", "wrong") == nil {
		t.Fatal("reached a folder without its key")
	}
	again := open(a["root"])
	if call("scan", a["key"]) == nil || call("scan", again["key"]) != nil || len(all.open) != 2 {
		t.Fatal("reconnecting must replace the key")
	}
	if err := call("close", again["key"]); err != nil {
		t.Fatal(err)
	}
	if call("scan", b["key"]) != nil || len(all.open) != 1 {
		t.Fatal("closing one folder closed the other")
	}
	if _, err := recall(again["resume"]); err == nil {
		t.Fatal("closed folder is still remembered")
	}
	if _, err := recall(b["resume"]); err != nil {
		t.Fatal(err)
	}
	// The previous version stored one object instead of a list.
	if err := os.WriteFile(rememberFile, []byte(`{"Folder":"x","Hash":"`+keyHash("k")+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if folder, err := recall("k"); err != nil || folder != "x" {
		t.Fatal(folder, err)
	}
}
