package agent

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/text"
)

// Import brings in what an agent remembered before memrc, and says how much of
// it was new. The agent's own files are only read.
func (s *Service) Import(ctx context.Context, id string) (int, error) {
	if id != "codex" {
		return 0, nil // Claude's are read all the time anyway
	}
	dirs, err := codex{}.Dirs(ctx)
	if err != nil || len(dirs) == 0 {
		return 0, err
	}
	notes, err := codexNotes(filepath.Join(dirs[0], "memories"))
	if err != nil {
		return 0, err
	}
	var drafts []memory.Draft
	for _, n := range notes {
		d := memory.Draft{Title: n.title, Body: n.body, Kind: n.kind, Agent: "codex", Global: true}
		if n.dir != "" {
			p, err := s.projects.Resolve(ctx, n.dir)
			if err != nil {
				return 0, err
			}
			if p != nil {
				d.Global, d.ProjectID = false, p.ID
			}
		}
		drafts = append(drafts, d)
	}
	return s.memories.Import(ctx, drafts, "codex")
}

// codexNote is one thing Codex remembered.
type codexNote struct{ title, body, kind, dir string }

var (
	taskGroup = regexp.MustCompile(`(?m)^# Task Group:?[ \t]*(.*)$`)
	groupDir  = regexp.MustCompile(`(?m)^applies_to:.*?\bcwd=(/[^;\n]*?)(?: and | or |[;,\n]|$)`)
	prefs     = regexp.MustCompile(`(?ms)^## User preferences[^\n]*\n(.*?)(?:^## |\z)`)
)

// codexNotes reads Codex's memory folder: its task groups, and what it noticed
// the user likes.
func codexNotes(dir string) ([]codexNote, error) {
	main, err := readOptional(filepath.Join(dir, "MEMORY.md"))
	if err != nil {
		return nil, err
	}
	var notes []codexNote
	starts := taskGroup.FindAllStringSubmatchIndex(main, -1)
	for i, at := range starts {
		end := len(main)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		n := codexNote{title: main[at[2]:at[3]], body: strings.TrimSpace(main[at[1]:end]), kind: "project"}
		if m := groupDir.FindStringSubmatch(n.body); m != nil {
			n.dir = strings.TrimSpace(m[1])
		}
		notes = append(notes, n.clean())
	}
	summary, err := readOptional(filepath.Join(dir, "memory_summary.md"))
	if err != nil {
		return nil, err
	}
	if m := prefs.FindStringSubmatch(summary); m != nil {
		for _, line := range strings.Split(m[1], "\n") {
			if item, ok := strings.CutPrefix(line, "- "); ok && strings.TrimSpace(item) != "" {
				notes = append(notes, codexNote{title: item, body: item, kind: "feedback"}.clean())
			}
		}
	}
	return notes, nil
}

// clean fits a note into a memory. Keys Codex wrote down don't come along.
func (n codexNote) clean() codexNote {
	n.title, n.body = text.HideKeys(text.OneLine(n.title)), text.HideKeys(n.body)
	if n.title == "" {
		n.title = text.OneLine(n.body)
	}
	if n.title == n.body {
		n.body = ""
	}
	if short := text.Clip(n.title, memory.MaxTitle); short != n.title {
		if n.body == "" {
			n.body = n.title
		}
		n.title = short
	}
	return n
}

func readOptional(path string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}
