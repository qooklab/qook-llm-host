package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	old := checkpointDir
	checkpointDir = t.TempDir()
	defer func() { checkpointDir = old }()
	ctx := context.Background()
	remote, repo := t.TempDir(), t.TempDir()
	run := func(dir string, args ...string) string {
		t.Helper()
		out, err := git(ctx, dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run(remote, "init", "-q", "--bare")
	run(repo, "init", "-q")
	run(repo, "config", "user.name", "t")
	run(repo, "config", "user.email", "t@example.com")
	run(repo, "config", "core.autocrlf", "false")
	dir := filepath.Join(repo, "app")
	writeTree(t, dir, map[string]string{"a.py": "a\n", "b.py": "b\n", "c.py": "c\n"})
	writeTree(t, repo, map[string]string{"outside.txt": "o\n"})
	run(repo, "add", "-A")
	run(repo, "commit", "-qm", "first")
	run(repo, "remote", "add", "origin", remote)
	run(repo, "push", "-qu", "origin", "HEAD")

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	// The person had already edited b.py before the agent touched it.
	writeTree(t, dir, map[string]string{"b.py": "b mine\n", "c.py": "c mine\n", ".env": "KEY=1\n"})
	writeTree(t, repo, map[string]string{"outside.txt": "changed\n"})
	for _, name := range []string{"a.py", "b.py"} {
		current, err := readSource(root, name)
		if err != nil {
			t.Fatal(err)
		}
		f := change{Path: name, Version: current.Version, Text: current.Text + "agent\n"}
		if err := keepBefore(root, dir, "t1", "x", []change{f}); err != nil {
			t.Fatal(err)
		}
		if _, err := saveSources(root, []change{f}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := gitStatus(ctx, root, dir)
	if err != nil {
		t.Fatal(err)
	}
	owner := map[string]string{}
	for _, f := range s.Files {
		owner[f.Path] = f.Owner
		if f.Path == ".env" && !f.Sensitive {
			t.Error("env not marked")
		}
	}
	if len(s.Files) != 4 || owner["a.py"] != "agent" || owner["b.py"] != "both" || owner["c.py"] != "user" {
		t.Fatal(owner)
	}
	diff, err := gitDiff(ctx, root, dir, []string{"a.py", ".env"}, true)
	if err != nil || !strings.Contains(diff, "+agent") || strings.Contains(diff, "KEY=1") {
		t.Error("diff", err, diff)
	}
	if _, err := gitDiff(ctx, root, dir, []string{"../outside.txt"}, false); err == nil {
		t.Error("path outside the folder accepted")
	}
	if err := gitStage(ctx, root, dir, []string{"c.py"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCommit(ctx, root, dir, "only a", []string{"a.py"}); err != nil {
		t.Fatal(err)
	}
	if got := run(repo, "show", "--name-only", "--format=", "HEAD"); strings.TrimSpace(got) != "app/a.py" {
		t.Error("committed", got)
	}
	s, _ = gitStatus(ctx, root, dir)
	if s.Ahead != 1 || len(s.Unpushed) != 1 || len(s.Files) != 3 {
		t.Fatal("after commit", s.Ahead, s.Files)
	}
	for _, f := range s.Files {
		if f.Path == "c.py" && f.Index != "M" {
			t.Error("staged file lost its state", f)
		}
	}
	if err := gitStage(ctx, root, dir, []string{"c.py"}, false); err != nil {
		t.Fatal(err)
	}
	// A new file and a deleted one can be committed too.
	writeTree(t, dir, map[string]string{"new.py": "n\n"})
	os.Remove(filepath.Join(dir, "c.py"))
	if _, err := gitCommit(ctx, root, dir, "add and remove", []string{"new.py", "c.py"}); err != nil {
		t.Fatal(err)
	}
	if _, err := gitPush(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if s, _ = gitStatus(ctx, root, dir); s.Ahead != 0 {
		t.Error("not pushed", s.Ahead)
	}
}
