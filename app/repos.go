package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/internal/teamapi"
)

const (
	deepest  = 6
	mostFind = 500
)

// TeamChoices lists the projects that could be shared with a team.
func (a *API) TeamChoices(teamID string) ([]choiceView, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]choiceView, error) {
		out := []choiceView{}
		here, err := projectsHere(ctx, app)
		if err != nil {
			return out, err
		}
		ctx, cancel := context.WithTimeout(ctx, teamWait)
		defer cancel()
		all, err := app.Team.Choices(ctx, func(in teamapi.Known) (known teamapi.KnownRepos, err error) {
			return known, app.Team.Ask(ctx, teamID, "POST", "/v1/known", in, &known)
		}, here)
		for _, x := range all {
			out = append(out, choiceFor(x))
		}
		return out, err
	})
}

// foundRepos is sent to the window while a folder is searched.
type foundRepos struct {
	Items []choiceView `json:"items"`
	Ended bool         `json:"ended"`
}

// ScanFolder asks for a folder and looks for repositories in it, and nowhere
// else. It returns right away, false if the user changed their mind; what it
// finds comes as "repos" events.
func (a *API) ScanFolder(title string) (bool, error) {
	dir, err := a.pick(title)
	if err != nil || dir == "" {
		return false, code(err)
	}
	app, err := a.open()
	if err != nil {
		return false, err
	}
	a.StopFolder()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	a.mu.Lock()
	a.stopFolder = stop
	a.mu.Unlock()
	go func() {
		defer stop()
		findRepos(ctx, filepath.Clean(dir), func(root string) {
			p, err := app.Projects.Resolve(ctx, root)
			if err == nil && p != nil {
				a.emit("repos", foundRepos{Items: []choiceView{choiceFor(app.Team.Look(ctx, *p))}})
			}
		})
		a.emit("repos", foundRepos{Items: []choiceView{}, Ended: true})
	}()
	return true, nil
}

// StopFolder stops looking.
func (a *API) StopFolder() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopFolder != nil {
		a.stopFolder()
	}
}

// findRepos finds the repositories in a folder. It doesn't follow links, so it
// never looks at anything outside.
func findRepos(ctx context.Context, dir string, found func(root string)) {
	n := 0
	filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil || n >= mostFind {
			return filepath.SkipAll
		}
		if err != nil || !e.IsDir() {
			return nil
		}
		name := e.Name()
		rel, _ := filepath.Rel(dir, path)
		if path != dir && (strings.HasPrefix(name, ".") || name == "node_modules" || strings.Count(rel, string(filepath.Separator)) >= deepest) {
			return filepath.SkipDir
		}
		if info, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
			if info.IsDir() { // not a worktree or a submodule
				n++
				found(path)
			}
			return filepath.SkipDir
		}
		return nil
	})
}
