package main

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A project index: what is in each file and what it depends on. It holds names
// and line numbers only, never file contents, and is kept under config/ so that
// nothing is written into the project itself.
type symbol struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Line int    `json:"line"`
	End  int    `json:"end"`
}

type fileIndex struct {
	Path    string   `json:"path"`
	Lang    string   `json:"lang"`
	Lines   int      `json:"lines"`
	Size    int64    `json:"size"`
	Changed int64    `json:"changed"` // modification time, to skip unchanged files
	Symbols []symbol `json:"symbols,omitempty"`
	Imports []string `json:"imports,omitempty"`
	Deps    []string `json:"deps,omitempty"` // imports that are files of this project
	Main    bool     `json:"main,omitempty"`
}

type projectIndex struct {
	Files     []*fileIndex   `json:"files"`
	Languages map[string]int `json:"languages"`
	Folders   map[string]int `json:"folders"`
	Entries   []string       `json:"entries"`
	Manifests []string       `json:"manifests"`
	Stack     []string       `json:"stack"`
	Build     []string       `json:"build"`
	Test      []string       `json:"test"`
	Branch    string         `json:"branch,omitempty"`
	Dirty     []string       `json:"dirty,omitempty"`
	Parsed    int            `json:"parsed"` // files analyzed this time
	Reused    int            `json:"reused"` // unchanged since the last time
}

var indexDir = "config/index"

var languages = map[string]string{
	".go": "Go", ".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".py": "Python", ".rs": "Rust", ".java": "Java", ".kt": "Kotlin",
	".cs": "C#", ".c": "C", ".h": "C", ".cpp": "C++", ".hpp": "C++", ".rb": "Ruby", ".php": "PHP",
	".swift": "Swift", ".dart": "Dart", ".vue": "Vue", ".svelte": "Svelte", ".html": "HTML", ".css": "CSS",
	".scss": "CSS", ".sql": "SQL", ".sh": "Shell", ".ps1": "PowerShell", ".md": "Markdown",
}

type pattern struct {
	re   *regexp.Regexp
	kind string
}

func patterns(list ...string) []pattern {
	out := []pattern{}
	for i := 0; i+1 < len(list); i += 2 {
		out = append(out, pattern{regexp.MustCompile(list[i+1]), list[i]})
	}
	return out
}

// Regular expressions are approximate; Go is parsed properly below.
var scriptSymbols = patterns(
	"function", `^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\*?\s*([\w$]+)`,
	"class", `^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+([\w$]+)`,
	"function", `^\s*(?:export\s+)?(?:const|let|var)\s+([\w$]+)\s*=\s*(?:async\s*)?(?:function|\([^)]*\)\s*=>|[\w$]+\s*=>)`,
	"method", `^\s+(?:static\s+|async\s+)*([\w$]+)\s*\([^)]*\)\s*\{\s*$`)
var typedSymbols = patterns(
	"class", `^\s*(?:[\w@]+\s+)*(?:class|interface|record|enum|struct|trait|object)\s+(\w+)`,
	"function", `^\s*(?:[\w]+\s+)*(?:fun|fn|func|def)\s+(?:<[^>]*>\s*)?(\w+)`,
	"method", `^\s*(?:(?:public|private|protected|internal|static|final|override|virtual|async)\s+)+[\w<>\[\],.?\s]*?\b(\w+)\s*\(`)
var cSymbols = patterns(
	"class", `^\s*(?:typedef\s+)?(?:class|struct|enum|union)\s+(\w+)`,
	"function", `^[A-Za-z_][\w\s\*:<>,&]*?\b([A-Za-z_]\w*)\s*\([^;]*$`)
var pythonSymbols = patterns("class", `^\s*class\s+(\w+)`, "function", `^\s*(?:async\s+)?def\s+(\w+)`)

var symbolPatterns = map[string][]pattern{
	"JavaScript": scriptSymbols, "TypeScript": scriptSymbols, "Vue": scriptSymbols, "Svelte": scriptSymbols, "HTML": scriptSymbols,
	"Python": pythonSymbols, "Ruby": typedSymbols, "Rust": typedSymbols, "Java": typedSymbols, "Kotlin": typedSymbols,
	"C#": typedSymbols, "Swift": typedSymbols, "Dart": typedSymbols, "PHP": scriptSymbols,
	"C": cSymbols, "C++": cSymbols,
}

var importPatterns = map[string]*regexp.Regexp{
	"JavaScript": regexp.MustCompile(`(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*)['"]([^'"\n]+)['"]`),
	"TypeScript": regexp.MustCompile(`(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*)['"]([^'"\n]+)['"]`),
	"Python":     regexp.MustCompile(`(?m)^\s*(?:from\s+([.\w]+)\s+import|import\s+([\w.]+))`),
	"Rust":       regexp.MustCompile(`(?m)^\s*(?:use|mod)\s+([\w:]+)`),
	"Java":       regexp.MustCompile(`(?m)^\s*import\s+(?:static\s+)?([\w.]+)`),
	"Kotlin":     regexp.MustCompile(`(?m)^\s*import\s+([\w.]+)`),
	"C":          regexp.MustCompile(`(?m)^\s*#include\s+"([^"]+)"`),
	"C++":        regexp.MustCompile(`(?m)^\s*#include\s+"([^"]+)"`),
	"HTML":       regexp.MustCompile(`(?:src|href)="([^"#?:]+\.(?:js|css))"`),
}

var keywords = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true, "else": true, "with": true, "do": true, "try": true, "new": true, "sizeof": true, "await": true}

// blockEnd finds the last line of what starts at line index i.
func blockEnd(lines []string, i int, python bool) int {
	if python {
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t"))
		end := i
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimLeft(lines[j], " \t")
			if t == "" {
				continue
			}
			if len(lines[j])-len(t) <= indent && !strings.HasPrefix(t, ")") {
				break
			}
			end = j
		}
		return end
	}
	depth, opened := 0, false
	for j := i; j < len(lines) && j < i+400; j++ {
		for _, c := range lines[j] {
			if c == '{' {
				depth++
				opened = true
			} else if c == '}' {
				depth--
			}
		}
		if opened && depth <= 0 || !opened && j > i+2 {
			return j
		}
	}
	return min(i+40, len(lines)-1)
}

func parseGo(f *fileIndex, text string) {
	set := gotoken.NewFileSet()
	// A file with errors still yields the part that could be read.
	tree, _ := parser.ParseFile(set, f.Path, text, parser.SkipObjectResolution)
	if tree == nil {
		return
	}
	line := func(p gotoken.Pos) int { return set.Position(p).Line }
	for _, i := range tree.Imports {
		f.Imports = append(f.Imports, strings.Trim(i.Path.Value, `"`))
	}
	for _, d := range tree.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			name, kind := d.Name.Name, "function"
			if d.Recv != nil && len(d.Recv.List) > 0 {
				t := d.Recv.List[0].Type
				if s, ok := t.(*ast.StarExpr); ok {
					t = s.X
				}
				if id, ok := t.(*ast.Ident); ok {
					name, kind = id.Name+"."+name, "method"
				}
			}
			f.Main = f.Main || name == "main" && tree.Name.Name == "main"
			f.Symbols = append(f.Symbols, symbol{name, kind, line(d.Pos()), line(d.End())})
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if t, ok := s.(*ast.TypeSpec); ok {
					f.Symbols = append(f.Symbols, symbol{t.Name.Name, "type", line(t.Pos()), line(t.End())})
				}
			}
		}
	}
}

func analyze(f *fileIndex, text string) {
	lines := strings.Split(text, "\n")
	f.Lines = len(lines)
	if f.Lang == "Go" {
		parseGo(f, text)
		return
	}
	for i, l := range lines {
		if len(l) > 400 || len(f.Symbols) >= 300 {
			continue
		}
		for _, p := range symbolPatterns[f.Lang] {
			m := p.re.FindStringSubmatch(l)
			if m == nil || keywords[m[1]] {
				continue
			}
			f.Symbols = append(f.Symbols, symbol{m[1], p.kind, i + 1, blockEnd(lines, i, f.Lang == "Python") + 1})
			f.Main = f.Main || m[1] == "main"
			break
		}
	}
	if re := importPatterns[f.Lang]; re != nil {
		for _, m := range re.FindAllStringSubmatch(text, 100) {
			for _, name := range m[1:] {
				if name != "" && !slices.Contains(f.Imports, name) {
					f.Imports = append(f.Imports, name)
				}
			}
		}
	}
	f.Main = f.Main || f.Lang == "Python" && strings.Contains(text, `__name__ == "__main__"`)
}

// resolve turns imports into files of the project, where it can.
func resolve(files []*fileIndex, module string) {
	known, folders := map[string]bool{}, map[string][]string{}
	for _, f := range files {
		known[f.Path] = true
		if f.Lang == "Go" && !strings.HasSuffix(f.Path, "_test.go") {
			folders[path.Dir(f.Path)] = append(folders[path.Dir(f.Path)], f.Path)
		}
	}
	for _, f := range files {
		f.Deps = nil
		add := func(names ...string) bool {
			for _, n := range names {
				if known[n] {
					if n != f.Path && !slices.Contains(f.Deps, n) {
						f.Deps = append(f.Deps, n)
					}
					return true
				}
			}
			return false
		}
		dir := path.Dir(f.Path)
		for _, spec := range f.Imports {
			switch f.Lang {
			case "Go":
				if module == "" || spec != module && !strings.HasPrefix(spec, module+"/") {
					continue
				}
				folder := strings.TrimPrefix(strings.TrimPrefix(spec, module), "/")
				if folder == "" {
					folder = "."
				}
				for _, n := range folders[folder] {
					add(n)
				}
			case "JavaScript", "TypeScript":
				if strings.HasPrefix(spec, ".") {
					p := path.Join(dir, spec)
					add(p, p+".js", p+".ts", p+".jsx", p+".tsx", p+".mjs", p+"/index.js", p+"/index.ts")
				}
			case "Python":
				dots := len(spec) - len(strings.TrimLeft(spec, "."))
				p := strings.ReplaceAll(spec[dots:], ".", "/")
				base := dir
				for range max(0, dots-1) {
					base = path.Dir(base)
				}
				if !add(path.Join(base, p)+".py", path.Join(base, p, "__init__.py")) && dots == 0 {
					add(p+".py", p+"/__init__.py")
				}
			default:
				add(path.Join(dir, spec), spec)
			}
		}
	}
}

var manifestNames = map[string]string{
	"go.mod": "Go", "package.json": "Node.js", "cargo.toml": "Rust", "pyproject.toml": "Python",
	"requirements.txt": "Python", "setup.py": "Python", "pom.xml": "Maven", "build.gradle": "Gradle",
	"build.gradle.kts": "Gradle", "cmakelists.txt": "CMake", "makefile": "Make", "dockerfile": "Docker",
	"composer.json": "PHP", "gemfile": "Ruby", "pubspec.yaml": "Dart",
}

// commands guesses how to build and test, from the manifest files alone.
func (x *projectIndex) commands(read func(string) string, names map[string]bool) {
	python := "python3"
	if os.PathSeparator == '\\' {
		python = "python"
	}
	if names["go.mod"] {
		x.Build, x.Test = append(x.Build, "go build ./..."), append(x.Test, "go test ./...")
	}
	if names["package.json"] {
		var p struct{ Scripts, Dependencies, DevDependencies map[string]string }
		json.Unmarshal([]byte(read("package.json")), &p)
		if p.Scripts["build"] != "" {
			x.Build = append(x.Build, "npm run build")
		}
		if p.Scripts["test"] != "" {
			x.Test = append(x.Test, "npm test")
		}
		for name, label := range map[string]string{"react": "React", "vue": "Vue", "svelte": "Svelte", "next": "Next.js", "express": "Express", "typescript": "TypeScript", "vite": "Vite", "jest": "Jest", "vitest": "Vitest"} {
			if p.Dependencies[name] != "" || p.DevDependencies[name] != "" {
				x.Stack = append(x.Stack, label)
			}
		}
	}
	if names["cargo.toml"] {
		x.Build, x.Test = append(x.Build, "cargo build"), append(x.Test, "cargo test")
	}
	if names["pom.xml"] {
		x.Build, x.Test = append(x.Build, "mvn -q compile"), append(x.Test, "mvn -q test")
	}
	if names["makefile"] {
		x.Build = append(x.Build, "make")
	}
	for _, f := range x.Files {
		base := path.Base(f.Path)
		if f.Lang == "Python" && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")) {
			x.Test = append(x.Test, python+" -m unittest discover")
			break
		}
	}
	if len(x.Test) == 0 {
		for _, f := range x.Files {
			if strings.HasSuffix(f.Path, ".test.cjs") || strings.HasSuffix(f.Path, "-test.cjs") {
				x.Test = append(x.Test, "node "+f.Path)
				break
			}
		}
	}
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=false"}, args...)...)
	consoleless(cmd)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err == nil
}

func indexFile(location string) string {
	return filepath.Join(indexDir, keyHash(strings.ToLower(location))[:24]+".json")
}

// buildIndex analyzes the project, reading again only the files that changed.
func buildIndex(ctx context.Context, root *os.Root, location string) (*projectIndex, error) {
	v, err := scanProject(root)
	if err != nil {
		return nil, err
	}
	old := map[string]*fileIndex{}
	var saved projectIndex
	if b, err := os.ReadFile(indexFile(location)); err == nil && json.Unmarshal(b, &saved) == nil {
		for _, f := range saved.Files {
			old[f.Path] = f
		}
	}
	x := &projectIndex{Files: []*fileIndex{}, Languages: map[string]int{}, Folders: map[string]int{}, Entries: []string{}, Manifests: []string{}, Stack: []string{}, Build: []string{}, Test: []string{}}
	rootNames := map[string]bool{}
	for _, name := range v.(map[string]any)["names"].([]string) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		st, err := root.Stat(name)
		if err != nil {
			continue
		}
		f := old[name]
		if f != nil && f.Size == st.Size() && f.Changed == st.ModTime().UnixNano() {
			x.Reused++
		} else {
			source, err := readSource(root, name)
			if err != nil {
				continue
			}
			f = &fileIndex{Path: name, Lang: languages[strings.ToLower(path.Ext(name))], Size: st.Size(), Changed: st.ModTime().UnixNano()}
			analyze(f, source.Text)
			x.Parsed++
		}
		x.Files = append(x.Files, f)
		if f.Lang != "" {
			x.Languages[f.Lang]++
		}
		top, _, nested := strings.Cut(name, "/")
		if !nested {
			top = "."
		}
		x.Folders[top]++
		base := strings.ToLower(path.Base(name))
		if label := manifestNames[base]; label != "" {
			x.Manifests = append(x.Manifests, name)
			if !slices.Contains(x.Stack, label) {
				x.Stack = append(x.Stack, label)
			}
		}
		if !nested {
			rootNames[base] = true
		}
		if f.Main || base == "index.html" || base == "main.py" || base == "manage.py" || base == "index.js" && !nested {
			x.Entries = append(x.Entries, name)
		}
	}
	read := func(name string) string {
		f, err := readSource(root, name)
		if err != nil {
			return ""
		}
		return f.Text
	}
	module := ""
	if m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindStringSubmatch(read("go.mod")); m != nil {
		module = m[1]
	}
	resolve(x.Files, module)
	x.commands(read, rootNames)
	if branch, ok := gitOutput(ctx, location, "rev-parse", "--abbrev-ref", "HEAD"); ok {
		x.Branch = strings.TrimSpace(branch)
		status, _ := gitOutput(ctx, location, "status", "--porcelain", "--untracked-files=all")
		for _, line := range strings.Split(status, "\n") {
			if len(line) > 3 && len(x.Dirty) < 100 {
				_, name, renamed := strings.Cut(line[3:], " -> ")
				if !renamed {
					name = line[3:]
				}
				x.Dirty = append(x.Dirty, strings.Trim(name, `"`))
			}
		}
	}
	if b, err := json.Marshal(x); err == nil && os.MkdirAll(indexDir, 0700) == nil {
		os.WriteFile(indexFile(location), b, 0600)
	}
	return x, nil
}
