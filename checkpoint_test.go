package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpoint(t *testing.T) {
	old := checkpointDir
	checkpointDir = t.TempDir()
	defer func() { checkpointDir = old }()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"a.go": "one\r\n", "b.go": "mine"})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	save := func(task, name, text string) {
		t.Helper()
		f := change{Path: name, Text: text}
		if current, err := readSource(root, name); err == nil {
			f.Version = current.Version
		}
		if err := keepBefore(root, dir, task, "title", []change{f}); err != nil {
			t.Fatal(err)
		}
		if _, err := saveSources(root, []change{f}); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	save("t1", "a.go", "two")
	save("t1", "a.go", "three")
	save("t1", "new.go", "added")
	save("t1", "b.go", "agent")
	// The user edits a file after the task.
	writeTree(t, dir, map[string]string{"b.go": "edited later"})

	list, err := listCheckpoints(root, dir)
	if err != nil || len(list) != 1 || len(list[0].Files) != 3 || list[0].Files[2].State != "conflict" {
		t.Fatal(err, list)
	}
	if _, err := restoreCheckpoint(root, dir, "t1", nil); err != nil {
		t.Fatal(err)
	}
	if read("a.go") != "one\r\n" || read("b.go") != "edited later" {
		t.Error("restore", read("a.go"), read("b.go"))
	}
	if _, err := os.Stat(filepath.Join(dir, "new.go")); !os.IsNotExist(err) {
		t.Error("new file kept")
	}

	// An edit of the user between two steps survives a restore.
	save("t2", "a.go", "agent first")
	writeTree(t, dir, map[string]string{"a.go": "user between"})
	save("t2", "a.go", "agent second")
	if _, err := restoreCheckpoint(root, dir, "t2", []string{"a.go"}); err != nil || read("a.go") != "user between" {
		t.Error("user edit lost", err, read("a.go"))
	}
	for i := range maxCheckpoints + 3 {
		save(string(rune('A'+i)), "a.go", string(rune('A'+i)))
	}
	if list, _ := listCheckpoints(root, dir); len(list) != maxCheckpoints {
		t.Error("limit", len(list))
	}
}
