package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Before Code Agent changes a file, its content is kept under config/, so a task
// can be taken back even after a restart and in folders without Git.
type savedFile struct {
	Path    string `json:"path"`
	Existed bool   `json:"existed"`
	Before  string `json:"before"`
	After   string `json:"after"` // hash of what the task last wrote
	Edits   int    `json:"edits"`
	Dirty   bool   `json:"dirty,omitempty"` // had uncommitted changes before
}

type checkpoint struct {
	ID    string      `json:"id"`
	Time  int64       `json:"time"`
	Title string      `json:"title"`
	Files []savedFile `json:"files"`
}

const maxCheckpoints = 20

var checkpointDir = "config/checkpoints"

func contentHash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func checkpointFile(location string) string {
	return filepath.Join(checkpointDir, keyHash(strings.ToLower(location))[:24]+".json")
}

func loadCheckpoints(location string) ([]checkpoint, error) {
	list := []checkpoint{}
	b, err := os.ReadFile(checkpointFile(location))
	if errors.Is(err, fs.ErrNotExist) {
		return list, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &list) != nil {
		// Keep the unreadable file for a person to look at and start over.
		return []checkpoint{}, os.Rename(checkpointFile(location), checkpointFile(location)+".bad")
	}
	return list, nil
}

func writeCheckpoints(location string, list []checkpoint) error {
	b, err := json.Marshal(list[max(0, len(list)-maxCheckpoints):])
	if err != nil {
		return err
	}
	if err := os.MkdirAll(checkpointDir, 0700); err != nil {
		return err
	}
	// Renamed into place, so a crash never leaves half a file.
	tmp := checkpointFile(location) + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, checkpointFile(location))
}

// keepBefore records the originals of files that are about to be written.
func keepBefore(root *os.Root, location, id, title string, files []change) error {
	if len(id) > 64 || len(files) > 12 {
		return errors.New("Invalid task")
	}
	list, err := loadCheckpoints(location)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(list, func(c checkpoint) bool { return c.ID == id })
	if at < 0 {
		name := []rune(title)
		list = append(list, checkpoint{ID: id, Title: string(name[:min(len(name), 120)])})
		at = len(list) - 1
	}
	c := list[at]
	c.Time = time.Now().UnixMilli()
	for _, f := range files {
		// A save that will be refused leaves no record.
		if len(f.Text) > 128<<10 || checkSource(root, f) != nil {
			return nil
		}
		old := ""
		if f.Version != "" {
			current, err := readSource(root, f.Path)
			if err != nil {
				return err
			}
			old = current.Text
		}
		i := slices.IndexFunc(c.Files, func(s savedFile) bool { return s.Path == f.Path })
		if i < 0 {
			c.Files = append(c.Files, savedFile{Path: f.Path})
			i = len(c.Files) - 1
		}
		s := &c.Files[i]
		// Someone else edited between two steps: start from their version, so
		// that restoring never throws their work away.
		if s.Edits == 0 || f.Version != s.After {
			s.Existed, s.Before = f.Version != "", old
			status, ok := gitOutput(context.Background(), location, "--literal-pathspecs", "status", "--porcelain", "--", f.Path)
			s.Dirty = ok && strings.TrimSpace(status) != ""
		}
		s.After = contentHash(f.Text)
		s.Edits++
	}
	// The newest task goes last, so the oldest is dropped first.
	list = append(slices.Delete(list, at, at+1), c)
	return writeCheckpoints(location, list)
}

// fileState says what restoring would do: "changed" can be restored,
// "restored" is already as before, "conflict" was changed by someone else.
func fileState(root *os.Root, s savedFile) (string, change) {
	current, err := readSource(root, s.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if !s.Existed {
			return "restored", current
		}
	case err != nil:
	case s.Existed && current.Text == s.Before:
		return "restored", current
	case current.Version == s.After:
		return "changed", current
	}
	return "conflict", current
}

type checkpointView struct {
	ID    string           `json:"id"`
	Time  int64            `json:"time"`
	Title string           `json:"title"`
	Files []checkpointPart `json:"files"`
}

type checkpointPart struct {
	Path  string `json:"path"`
	IsNew bool   `json:"isNew"`
	State string `json:"state"`
}

// listCheckpoints returns the newest first, without file contents.
func listCheckpoints(root *os.Root, location string) ([]checkpointView, error) {
	list, err := loadCheckpoints(location)
	if err != nil {
		return nil, err
	}
	out := []checkpointView{}
	for _, c := range slices.Backward(list) {
		v := checkpointView{ID: c.ID, Time: c.Time, Title: c.Title, Files: []checkpointPart{}}
		for _, s := range c.Files {
			state, _ := fileState(root, s)
			v.Files = append(v.Files, checkpointPart{s.Path, !s.Existed, state})
		}
		out = append(out, v)
	}
	return out, nil
}

// restoreCheckpoint puts the files of a task, or the chosen ones, back. Files
// changed since the task are left alone and reported.
func restoreCheckpoint(root *os.Root, location, id string, paths []string) (any, error) {
	list, err := loadCheckpoints(location)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(list, func(c checkpoint) bool { return c.ID == id })
	if at < 0 {
		return nil, errors.New("Restore point not found")
	}
	restored, skipped := []string{}, []string{}
	for _, s := range list[at].Files {
		if len(paths) > 0 && !slices.Contains(paths, s.Path) {
			continue
		}
		state, current := fileState(root, s)
		switch {
		case state == "restored":
			continue
		case state == "conflict":
			skipped = append(skipped, s.Path)
			continue
		case !s.Existed:
			err = root.Remove(s.Path)
		default:
			err = writeSource(root, change{Path: s.Path, Version: current.Version, Text: s.Before})
		}
		if err != nil {
			return nil, fmt.Errorf("Restored %v; stopped at %s: %w", restored, s.Path, err)
		}
		restored = append(restored, s.Path)
	}
	return map[string]any{"restored": restored, "skipped": skipped}, nil
}
