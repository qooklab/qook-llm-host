package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Git for Code Agent: what changed and who changed it, committing only the
// chosen files, and pushing after the person approves. Never forces.
type gitFile struct {
	Path      string `json:"path"`
	From      string `json:"from,omitempty"` // old name of a renamed file
	Index     string `json:"index"`
	Work      string `json:"work"`
	Owner     string `json:"owner"` // "agent", "both" or "user"
	Sensitive bool   `json:"sensitive"`
}

type gitState struct {
	Repo     bool      `json:"repo"`
	Branch   string    `json:"branch"`
	Upstream string    `json:"upstream"`
	Ahead    int       `json:"ahead"`
	Behind   int       `json:"behind"`
	Unpushed []string  `json:"unpushed"`
	Files    []gitFile `json:"files"`
	Log      []string  `json:"log"`
}

// git runs one command and returns its output, or what it said went wrong.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=false", "--literal-pathspecs"}, args...)...)
	consoleless(cmd)
	cmd.Dir = dir
	// A password prompt would hang unseen; a credential window may still open.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, said limitedOutput
	cmd.Stdout, cmd.Stderr = &out, &said
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(string(said.buf) + "\n" + string(out.buf))
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", args[0], text)
	}
	return string(out.buf), nil
}

// sensitive names are left unchecked and their content is not given to the model.
func sensitive(name string) bool {
	n := strings.ToLower(path.Base(name))
	for _, k := range []string{"secret", "credential", "id_rsa", "id_ed25519", "private_key", "service-account", "service_account"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return strings.HasPrefix(n, ".env") || strings.HasSuffix(n, ".pem") || strings.HasSuffix(n, ".key") || strings.HasSuffix(n, ".pfx")
}

// owners tells the agent's changes from the person's, by the restore points.
func owners(root *os.Root, location string) map[string]string {
	list, _ := loadCheckpoints(location)
	last, mixed := map[string]string{}, map[string]bool{}
	for _, c := range list { // oldest first
		for _, s := range c.Files {
			if !s.Dirty {
				mixed[s.Path] = false
			} else if contentHash(s.Before) != last[s.Path] {
				mixed[s.Path] = true
			}
			last[s.Path] = s.After
		}
	}
	out := map[string]string{}
	for name, after := range last {
		current, err := readSource(root, name)
		if err == nil && current.Version == after && !mixed[name] {
			out[name] = "agent"
		} else {
			out[name] = "both"
		}
	}
	return out
}

// gitFiles lists what differs from the last commit, inside the project folder.
func gitFiles(ctx context.Context, root *os.Root, location string) ([]gitFile, error) {
	prefix, err := git(ctx, location, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	prefix = strings.TrimSpace(prefix)
	out, err := git(ctx, location, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", ".")
	if err != nil {
		return nil, err
	}
	whose := owners(root, location)
	files := []gitFile{}
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts) && len(files) < 500; i++ {
		p := parts[i]
		if len(p) < 4 {
			continue
		}
		f := gitFile{Index: p[:1], Work: p[1:2], Path: strings.TrimPrefix(p[3:], prefix)}
		if (f.Index == "R" || f.Index == "C") && i+1 < len(parts) {
			i++
			f.From = strings.TrimPrefix(parts[i], prefix)
		}
		if f.Owner = whose[f.Path]; f.Owner == "" {
			f.Owner = "user"
		}
		f.Sensitive = sensitive(f.Path)
		files = append(files, f)
	}
	return files, nil
}

func gitStatus(ctx context.Context, root *os.Root, location string) (gitState, error) {
	s := gitState{Files: []gitFile{}, Log: []string{}, Unpushed: []string{}}
	if _, err := git(ctx, location, "rev-parse", "--is-inside-work-tree"); err != nil {
		return s, nil
	}
	s.Repo = true
	line := func(args ...string) string {
		out, _ := git(ctx, location, args...)
		return strings.TrimSpace(out)
	}
	lines := func(args ...string) []string {
		if out := line(args...); out != "" {
			return strings.Split(out, "\n")
		}
		return []string{}
	}
	s.Branch = line("symbolic-ref", "--short", "-q", "HEAD")
	if s.Upstream = line("rev-parse", "--abbrev-ref", "@{upstream}"); s.Upstream != "" {
		if n := strings.Fields(line("rev-list", "--left-right", "--count", "@{upstream}...HEAD")); len(n) == 2 {
			s.Behind, _ = strconv.Atoi(n[0])
			s.Ahead, _ = strconv.Atoi(n[1])
		}
		s.Unpushed = lines("log", "-30", "--format=%h %s", "@{upstream}..HEAD")
	}
	s.Log = lines("log", "-10", "--date=short", "--format=%h %ad %s")
	var err error
	s.Files, err = gitFiles(ctx, root, location)
	return s, err
}

// chosen returns the listed changes for these paths; nothing else can be named.
func chosen(ctx context.Context, root *os.Root, location string, paths []string) ([]gitFile, error) {
	files, err := gitFiles(ctx, root, location)
	if err != nil {
		return nil, err
	}
	out := []gitFile{}
	for _, p := range paths {
		i := slices.IndexFunc(files, func(f gitFile) bool { return f.Path == p })
		if i < 0 {
			return nil, fmt.Errorf("No change to %s; refresh the list", p)
		}
		out = append(out, files[i])
	}
	if len(out) == 0 {
		return nil, errors.New("Choose at least one file")
	}
	return out, nil
}

// gitDiff shows the chosen changes against the last commit. With safe, sensitive
// files are named but not shown, as the text goes to the model.
func gitDiff(ctx context.Context, root *os.Root, location string, paths []string, safe bool) (string, error) {
	files, err := chosen(ctx, root, location, paths)
	if err != nil {
		return "", err
	}
	_, headErr := git(ctx, location, "rev-parse", "--verify", "-q", "HEAD")
	var b strings.Builder
	for _, f := range files {
		if b.Len() > 96<<10 {
			b.WriteString("… more files not shown\n")
			break
		}
		switch {
		case safe && f.Sensitive:
			fmt.Fprintf(&b, "%s: content not shown\n", f.Path)
		case f.Index == "?":
			current, err := readSource(root, f.Path)
			if err != nil {
				fmt.Fprintf(&b, "new file %s (not shown: binary, large or excluded)\n", f.Path)
				continue
			}
			fmt.Fprintf(&b, "new file %s\n+%s\n", f.Path, strings.ReplaceAll(strings.TrimRight(current.Text, "\n"), "\n", "\n+"))
		default:
			args := []string{"diff", "--no-ext-diff", "--no-textconv", "--relative"}
			if headErr == nil {
				args = append(args, "HEAD")
			} else {
				args = append(args, "--cached")
			}
			args = append(args, "--", f.Path)
			if f.From != "" {
				args = append(args, f.From)
			}
			out, err := git(ctx, location, args...)
			if err != nil {
				return "", err
			}
			b.WriteString(out)
		}
	}
	return b.String(), nil
}

// unstagedPaths are those "git add" still has something to do for.
func unstagedPaths(files []gitFile) []string {
	out := []string{}
	for _, f := range files {
		if f.Work != " " {
			out = append(out, f.Path)
		}
	}
	return out
}

func gitStage(ctx context.Context, root *os.Root, location string, paths []string, stage bool) error {
	files, err := chosen(ctx, root, location, paths)
	if err != nil {
		return err
	}
	var args []string
	if stage {
		if args = unstagedPaths(files); len(args) == 0 {
			return nil
		}
		args = append([]string{"add", "--"}, args...)
	} else {
		args = []string{"reset", "-q", "--"}
		for _, f := range files {
			args = append(args, f.Path)
			if f.From != "" {
				args = append(args, f.From)
			}
		}
	}
	_, err = git(ctx, location, args...)
	return err
}

// gitCommit commits the chosen files as they are now; whatever else is staged
// stays staged.
func gitCommit(ctx context.Context, root *os.Root, location, message string, paths []string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 500 {
		return "", errors.New("Enter a commit message")
	}
	files, err := chosen(ctx, root, location, paths)
	if err != nil {
		return "", err
	}
	if add := unstagedPaths(files); len(add) > 0 {
		if _, err := git(ctx, location, append([]string{"add", "--"}, add...)...); err != nil {
			return "", err
		}
	}
	// The message is passed as an argument, so it needs no shell quoting.
	args := []string{"commit", "-m", message, "--"}
	for _, f := range files {
		args = append(args, f.Path)
		if f.From != "" {
			args = append(args, f.From)
		}
	}
	return git(ctx, location, args...)
}

// gitPush sends the current branch to its upstream, without force.
func gitPush(ctx context.Context, location string) (string, error) {
	if _, err := git(ctx, location, "push", "--porcelain"); err != nil {
		return "", err
	}
	return "pushed", nil
}
