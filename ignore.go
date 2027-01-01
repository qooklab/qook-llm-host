package main

import (
	"io"
	"os"
	"path"
	"regexp"
	"strings"
)

// The .gitignore rules of a project, so that what Git leaves out is not listed,
// searched or sent to the model either.
type ignoreRule struct {
	base            string // folder of the .gitignore, "" for the root
	re              *regexp.Regexp
	negate, dirOnly bool
}

type ignoreList []ignoreRule

func globRegexp(glob string) (*regexp.Regexp, error) {
	var b strings.Builder
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '[':
			if end := strings.IndexByte(glob[i+1:], ']'); end >= 0 {
				class := glob[i : i+end+2]
				b.WriteString(strings.Replace(class, "[!", "[^", 1))
				i += end + 1
			} else {
				b.WriteString(`\[`)
			}
		case c == '\\' && i+1 < len(glob):
			i++
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		default:
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	return regexp.Compile("^" + b.String() + "$")
}

// add reads the rules of one .gitignore file found in the folder base.
func (list ignoreList) add(base, text string) ignoreList {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \r\t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rule := ignoreRule{base: base}
		if strings.HasPrefix(line, "!") {
			rule.negate, line = true, line[1:]
		}
		if strings.HasSuffix(line, "/") {
			rule.dirOnly, line = true, strings.TrimRight(line, "/")
		}
		// A slash inside the pattern ties it to the folder of the file.
		if !strings.Contains(line, "/") {
			line = "**/" + line
		}
		re, err := globRegexp(strings.TrimPrefix(line, "/"))
		if err != nil {
			continue
		}
		rule.re = re
		list = append(list, rule)
	}
	return list
}

func (list ignoreList) load(root *os.Root, dir string) ignoreList {
	f, err := root.Open(path.Join(dir, ".gitignore"))
	if err != nil {
		return list
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return list
	}
	if dir == "." {
		dir = ""
	}
	return list.add(dir, string(b))
}

// match applies the rules in order; the last one that fits decides.
func (list ignoreList) match(name string, isDir bool) bool {
	ignored := false
	for _, r := range list {
		if r.dirOnly && !isDir {
			continue
		}
		rel := name
		if r.base != "" {
			var ok bool
			if rel, ok = strings.CutPrefix(name, r.base+"/"); !ok {
				continue
			}
		}
		if r.re.MatchString(rel) {
			ignored = !r.negate
		}
	}
	return ignored
}
