package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/text"
)

var exported = regexp.MustCompile(`^m\d+ .*\.md$`)

// Export writes every memory as a Markdown file, one folder per project, and
// says how many. It's for people to read; memrc never reads it back.
func (a *App) Export(ctx context.Context) (int, error) {
	all, err := a.Memories.List(ctx, memory.Filter{})
	if err != nil {
		return 0, err
	}
	folders, err := a.exportFolders(ctx)
	if err != nil {
		return 0, err
	}
	keep := map[string]bool{}
	for _, m := range all {
		path := filepath.Join(a.ExportDir(), folders[m.ProjectID], fileName(m))
		keep[path] = true
		if err := writeIfChanged(path, page(m)); err != nil {
			return 0, err
		}
	}
	return len(all), a.sweep(keep)
}

// exportFolders gives each project a folder name. Two projects with the same
// name get a piece of their ID to tell them apart.
func (a *App) exportFolders(ctx context.Context) (map[string]string, error) {
	projects, err := a.Projects.List(ctx)
	if err != nil {
		return nil, err
	}
	times := map[string]int{"global": 1}
	for _, p := range projects {
		times[strings.ToLower(safe(p.Name))]++
	}
	folders := map[string]string{"": "global"}
	for _, p := range projects {
		name := safe(p.Name)
		if times[strings.ToLower(name)] > 1 {
			name += " " + p.ID[max(0, len(p.ID)-6):]
		}
		folders[p.ID] = name
	}
	return folders, nil
}

// sweep removes our own files for memories that are gone. Anything else in
// there isn't ours to delete.
func (a *App) sweep(keep map[string]bool) error {
	return filepath.WalkDir(a.ExportDir(), func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || keep[path] || !exported.MatchString(e.Name()) {
			return ignoreMissing(err)
		}
		return os.Remove(path)
	})
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func page(m memory.Memory) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", m.Title)
	if m.Summary != "" && m.Summary != m.Title {
		fmt.Fprintf(&b, "%s\n\n", m.Summary)
	}
	if m.Body != "" {
		fmt.Fprintf(&b, "%s\n\n", m.Body)
	}
	if m.Quote != "" {
		fmt.Fprintf(&b, "> %s\n\n", strings.ReplaceAll(m.Quote, "\n", "\n> "))
	}
	fmt.Fprintf(&b, "---\n%s, %s, %s\n", m.Ref(), m.Kind, time.UnixMilli(m.UpdatedAt).Format("2006-01-02"))
	return text.HideKeys(b.String())
}

func fileName(m memory.Memory) string {
	return fmt.Sprintf("%s %s.md", m.Ref(), safe(text.Clip(m.Title, 50)))
}

var unsafe = regexp.MustCompile(`[\x00-\x1f/\\:*?"<>|]+`)

// safe makes a string usable as a file name everywhere.
func safe(s string) string {
	s = strings.Trim(unsafe.ReplaceAllString(text.HideKeys(s), " "), " .")
	if s == "" {
		return "untitled"
	}
	return s
}

func writeIfChanged(path, body string) error {
	if old, err := os.ReadFile(path); err == nil && string(old) == body {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o600)
}
