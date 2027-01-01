package main

import (
	"cmp"
	"math"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Picks the parts of the project that a request is about, so that a small model
// sees the relevant code without being sent everything. Word matching only: no
// embedding model is needed.
type snippet struct {
	Path   string  `json:"path"`
	Start  int     `json:"start"`
	End    int     `json:"end"`
	Name   string  `json:"name"`
	Reason string  `json:"reason"`
	Text   string  `json:"text"`
	Tokens int     `json:"tokens"`
	score  float64 // rank before packing
}

// tokenCount errs high like the page does: non-ASCII costs about one token per
// character and code about one per three.
func tokenCount(s string) int {
	n := 0.0
	for _, r := range s {
		if r < 128 {
			n += 1.0 / 3
		} else {
			n++
		}
	}
	return int(math.Ceil(n))
}

var wordRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*|\p{Hangul}+`)
var stopWords = map[string]bool{"the": true, "and": true, "for": true, "this": true, "that": true, "with": true, "from": true, "file": true, "code": true, "add": true, "fix": true, "in": true, "to": true, "of": true, "is": true, "it": true, "an": true, "be": true, "on": true, "py": true, "go": true, "js": true}

// queryWords splits identifiers into their parts and Korean into syllable pairs.
func queryWords(query string) []string {
	out := []string{}
	add := func(w string) {
		w = strings.ToLower(w)
		if len([]rune(w)) > 1 && !stopWords[w] && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	for _, w := range wordRe.FindAllString(query, 60) {
		r := []rune(w)
		if unicode.Is(unicode.Hangul, r[0]) {
			for i := 0; i+1 < len(r); i++ {
				add(string(r[i : i+2]))
			}
			continue
		}
		add(w)
		part := []rune{}
		for i, c := range r {
			if c == '_' || i > 0 && unicode.IsUpper(c) && unicode.IsLower(r[i-1]) {
				add(string(part))
				part = part[:0]
			}
			if c != '_' {
				part = append(part, c)
			}
		}
		add(string(part))
	}
	return out
}

const maxSnippetLines = 60

// pickContext returns up to eight pieces of code within the token budget,
// best first. recent lists files changed in this session.
func pickContext(root *os.Root, x *projectIndex, query string, recent []string, budget int) []snippet {
	words := queryWords(query)
	type loaded struct {
		file  *fileIndex
		lines []string
		low   []string
	}
	files, seen := []loaded{}, map[string]int{}
	for _, f := range x.Files {
		// Documents describe the code; only code is quoted unless named.
		if (f.Lang == "Markdown" || f.Lang == "") && !strings.Contains(query, path.Base(f.Path)) {
			continue
		}
		source, err := readSource(root, f.Path)
		if err != nil {
			continue
		}
		low := strings.ToLower(source.Text)
		for _, w := range words {
			if strings.Contains(low, w) {
				seen[w]++
			}
		}
		files = append(files, loaded{f, strings.Split(source.Text, "\n"), strings.Split(low, "\n")})
	}
	rare := func(w string) float64 { return math.Log(1 + float64(len(files))/float64(1+seen[w])) }

	found, best := []snippet{}, map[string]float64{}
	for _, l := range files {
		f := l.file
		named := strings.Contains(query, path.Base(f.Path))
		changed := slices.Contains(recent, f.Path) || slices.Contains(x.Dirty, f.Path)
		pathLow := strings.ToLower(f.Path)
		ranges := f.Symbols
		if len(ranges) == 0 || named {
			// Without symbols, the lines around the first match are shown.
			at := 0
			for i, line := range l.low {
				if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(line, w) }) {
					at = i
					break
				}
			}
			if len(f.Symbols) == 0 {
				ranges = []symbol{{Name: path.Base(f.Path), Line: max(1, at-7), End: min(len(l.lines), at+25)}}
			}
		}
		for _, s := range ranges {
			start, end := max(1, s.Line), min(len(l.lines), s.End, s.Line+maxSnippetLines-1)
			if start > end {
				continue
			}
			body := strings.Join(l.low[start-1:end], "\n")
			name := strings.ToLower(s.Name)
			score, reasons := 0.0, []string{}
			matched := []string{}
			for _, w := range words {
				hit := false
				if strings.Contains(name, w) {
					score += 5 * rare(w)
					hit = true
				}
				if strings.Contains(pathLow, w) {
					score += 1.5 * rare(w)
					hit = true
				}
				if n := strings.Count(body, w); n > 0 {
					score += float64(min(n, 3)) * rare(w) / 2
					hit = true
				}
				if hit && len(matched) < 3 {
					matched = append(matched, w)
				}
			}
			if named {
				score += 20
				reasons = append(reasons, "named")
			}
			if len(matched) > 0 {
				reasons = append(reasons, strings.Join(matched, ", "))
			}
			if score == 0 {
				continue
			}
			if changed {
				score *= 1.5
				reasons = append(reasons, "changed")
			}
			best[f.Path] = max(best[f.Path], score)
			found = append(found, snippet{Path: f.Path, Start: start, End: end, Name: s.Name, Reason: strings.Join(reasons, " · "), Text: strings.Join(l.lines[start-1:end], "\n"), score: score})
		}
	}
	// What the best files depend on is likely needed too.
	top := []string{}
	for p := range best {
		top = append(top, p)
	}
	slices.SortFunc(top, func(a, b string) int { return cmp.Or(cmp.Compare(best[b], best[a]), strings.Compare(a, b)) })
	wanted := map[string]bool{}
	for _, p := range top[:min(3, len(top))] {
		for _, f := range x.Files {
			if f.Path == p {
				for _, d := range f.Deps {
					wanted[d] = true
				}
			}
		}
	}
	for i := range found {
		if wanted[found[i].Path] {
			found[i].score *= 1.3
			found[i].Reason += " · dependency"
		}
	}
	slices.SortStableFunc(found, func(a, b snippet) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.Path, b.Path), cmp.Compare(a.Start, b.Start))
	})
	picked, perFile := []snippet{}, map[string]int{}
	for _, s := range found {
		if len(picked) >= 8 || perFile[s.Path] >= 3 {
			continue
		}
		// Weak matches are noise for a small model.
		if s.score < found[0].score/4 {
			break
		}
		if slices.ContainsFunc(picked, func(p snippet) bool { return p.Path == s.Path && s.Start <= p.End && p.Start <= s.End }) {
			continue
		}
		s.Tokens = tokenCount(s.Text) + 12
		if s.Tokens > budget {
			continue
		}
		budget -= s.Tokens
		perFile[s.Path]++
		picked = append(picked, s)
	}
	return picked
}
