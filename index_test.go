package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIgnoreRules(t *testing.T) {
	list := ignoreList(nil).add("", "# c\n*.log\n/only-root.txt\nout/\n**/tmp/*\n!keep.log\ndocs/*.md\n").add("web", "local.js\n")
	for name, want := range map[string]bool{
		"a.log": true, "x/y/a.log": true, "keep.log": false, "only-root.txt": true, "x/only-root.txt": false,
		"x/tmp/a.go": true, "docs/a.md": true, "x/docs/a.md": false, "web/local.js": true, "web/a/local.js": true, "local.js": false,
	} {
		if got := list.match(name, false); got != want {
			t.Error(name, got)
		}
	}
	if !list.match("out", true) || list.match("out", false) {
		t.Error("folder rule")
	}
}

func TestIndexAndContext(t *testing.T) {
	old := indexDir
	indexDir = t.TempDir()
	defer func() { indexDir = old }()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":            "module shop\n\ngo 1.24\n",
		"main.go":           "package main\n\nimport \"shop/price\"\n\nfunc main() { _ = price.Discount(1, 2) }\n",
		"price/price.go":    "package price\n\n// Discount lowers a price.\nfunc Discount(total, percent int) int {\n\treturn total - total*percent/100\n}\n",
		"price/other.go":    "package price\n\nfunc Unrelated() {}\n",
		"web/app.js":        "import {a} from './util'\nexport function renderCart(items) {\n  return a(items)\n}\n",
		"web/util.js":       "export const a = x => x\n",
		"tool/run.py":       "import os\n\nclass Runner:\n    def start(self):\n        return os.name\n\nvalue = 1\n",
		".gitignore":        "generated/\n*.tmp.js\n",
		"generated/x.go":    "package x\n",
		"web/cache.tmp.js":  "var cached\n",
		"config/secret.txt": "password",
	})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	x, err := buildIndex(context.Background(), root, dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*fileIndex{}
	for _, f := range x.Files {
		files[f.Path] = f
	}
	for _, name := range []string{"generated/x.go", "web/cache.tmp.js", "config/secret.txt"} {
		if files[name] != nil {
			t.Error("listed", name)
		}
	}
	if !slices.Contains(files["main.go"].Deps, "price/price.go") || !files["main.go"].Main {
		t.Error("go deps", files["main.go"])
	}
	if !slices.Contains(files["web/app.js"].Deps, "web/util.js") || files["web/app.js"].Symbols[0].Name != "renderCart" || files["web/app.js"].Symbols[0].End != 4 {
		t.Error("js", files["web/app.js"])
	}
	if s := files["tool/run.py"].Symbols; len(s) != 2 || s[0].Name != "Runner" || s[0].End != 5 {
		t.Error("python", s)
	}
	if x.Test[0] != "go test ./..." || !slices.Contains(x.Entries, "main.go") || x.Languages["Go"] != 3 {
		t.Error("summary", x.Test, x.Entries, x.Languages)
	}

	picked := pickContext(root, x, "할인(Discount) 계산이 틀렸어. percent 확인", nil, 1000)
	if len(picked) == 0 || picked[0].Path != "price/price.go" || !strings.Contains(picked[0].Text, "percent/100") {
		t.Fatal("context", picked)
	}
	for _, s := range picked {
		if s.Name == "Unrelated" {
			t.Error("noise", s)
		}
	}
	if len(pickContext(root, x, "Discount", nil, 5)) != 0 {
		t.Error("budget ignored")
	}

	// Only the changed file is read again.
	later := time.Now().Add(time.Hour)
	writeTree(t, dir, map[string]string{"price/other.go": "package price\n\nfunc Renamed() {}\n"})
	os.Chtimes(filepath.Join(dir, "price", "other.go"), later, later)
	again, err := buildIndex(context.Background(), root, dir)
	if err != nil || again.Parsed != 1 || again.Reused != len(x.Files)-1 {
		t.Fatal("incremental", err, again.Parsed, again.Reused)
	}
}
