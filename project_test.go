package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProject(t *testing.T) {
	d := t.TempDir()
	p := new(workspace)
	if err := p.connect(d); err != nil {
		t.Fatal(err)
	}
	defer p.root.Close()
	ctx := context.Background()
	if _, e := p.dispatch(ctx, projectRequest{Action: "run", Command: "echo nope"}, ""); e == nil {
		t.Fatal("unpaired run")
	}
	pair := projectRequest{Action: "pair", Code: p.pair}
	if _, e := p.dispatch(ctx, pair, ""); e != nil {
		t.Fatal(e)
	}
	if _, e := p.dispatch(ctx, pair, ""); e == nil {
		t.Fatal("pair replay")
	}
	req := httptest.NewRequest("POST", "http://"+addr+"/api/project", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	new(workspaces).ServeHTTP(res, req)
	if res.Code != 403 {
		t.Fatal("missing origin")
	}
	for _, n := range []string{"../out.go", "/abs.py", "C:/other.go", "a\\b.js", ".git/config.js", "x/.env", "credentials.json", "a/../b.ts", "bin/a.go"} {
		if _, e := saveSources(p.root, []change{{Path: n, Text: "x"}}); e == nil {
			t.Fatal(n)
		}
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(d, "link")); e == nil {
		if _, e := saveSources(p.root, []change{{Path: "link/out.py", Text: "x"}}); e == nil {
			t.Fatal("link")
		}
	}
	files := []change{{Path: "src/math.py", Text: "a=2"}, {Path: "test.py", Text: "x=3"}}
	if _, e := saveSources(p.root, files); e != nil {
		t.Fatal(e)
	}
	if _, e := saveSources(p.root, files); e == nil {
		t.Fatal("overwrite")
	}
	v, e := scanProject(p.root)
	if e != nil || len(v.(map[string]any)["names"].([]string)) != 2 {
		t.Fatal(v, e)
	}
	for i := range files {
		files[i], e = readSource(p.root, files[i].Path)
		if e != nil {
			t.Fatal(e)
		}
		files[i].Text = "x=4"
	}
	if e = os.WriteFile(filepath.Join(d, "test.py"), []byte("external"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = saveSources(p.root, files); e == nil {
		t.Fatal("conflict")
	}
	if f, _ := readSource(p.root, files[0].Path); f.Text != "a=2" {
		t.Fatal("partial update")
	}
	if _, e = saveSources(p.root, files[:1]); e != nil {
		t.Fatal(e)
	}
	cmd, e := runProject(ctx, d, "echo QOOK; exit 7")
	if e != nil || cmd.(map[string]any)["exit"] != 7 || !strings.Contains(cmd.(map[string]any)["output"].(string), "QOOK") {
		t.Fatal(cmd, e)
	}
}

func TestCommandChangesAreListed(t *testing.T) {
	got := changedFiles(map[string]string{"a.go": "1 1", "b.go": "1 1", "c.go": "1 1"}, map[string]string{"a.go": "1 1", "b.go": "2 5", "d.go": "1 1"})
	if strings.Join(got, ",") != "b.go,c.go,d.go" {
		t.Fatal(got)
	}
}
