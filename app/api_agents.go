package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/agent"
	"github.com/zriyox/memrc/internal/claudefs"
	"github.com/zriyox/memrc/internal/home"
)

// Agents says how each agent is doing.
func (a *API) Agents() ([]agentRow, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]agentRow, error) { return agentRows(ctx, app) })
}

// AddClaudeFolder asks where Claude keeps its files, for when that isn't the
// usual place. It returns false if the user changed their mind.
func (a *API) AddClaudeFolder(title string) (bool, error) {
	dir, err := a.pick(title)
	if err != nil || dir == "" {
		return false, code(err)
	}
	return with(a, func(ctx context.Context, app *core.App) (bool, error) {
		if info, err := os.Stat(filepath.Join(dir, "projects")); err != nil || !info.IsDir() {
			return false, errNotClaude
		}
		if err := app.Memories.AddClaudeDir(ctx, dir); err != nil {
			return false, err
		}
		_, err := app.Sync(ctx)
		return err == nil, err
	})
}

// lookAround finds Claude's folders that aren't in the usual place. The app isn't
// started by Claude, so nobody tells it.
func (a *API) lookAround() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dirs := claudefs.Search(ctx)
	app, err := a.open()
	if err != nil {
		return
	}
	for _, dir := range dirs {
		if err := app.Memories.AddClaudeDir(ctx, dir); err != nil {
			logProblem("look around", err)
			return
		}
	}
	if _, err := app.Sync(ctx); err != nil {
		logProblem("look around", err)
	}
}

// agentPlan is what turning one on or off would change.
type agentPlan struct {
	Token string       `json:"token"`
	Items []planChange `json:"items"`
}

type planChange struct {
	File  string `json:"file"`
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	After string `json:"after"`
}

// PlanAgent works out what turning an agent on or off would change.
func (a *API) PlanAgent(id string, on bool) (agentPlan, error) {
	return with(a, func(ctx context.Context, app *core.App) (agentPlan, error) {
		out := agentPlan{Items: []planChange{}}
		if on {
			if err := install(app); err != nil {
				return out, err
			}
		}
		p, err := app.Agents.Plan(ctx, id, on)
		out.Token = p.Token
		for _, c := range p.Changes {
			if c.Kind == "file" || c.Kind == "note" || c.Kind == "hooks" {
				c.After = "" // a whole file is too much to show
			}
			out.Items = append(out.Items, planChange{short(c.File), c.Kind, c.Key, c.After})
		}
		return out, err
	})
}

// short is how people write a path in their own folder.
func short(path string) string {
	if rest, ok := strings.CutPrefix(path, home.User()+string(filepath.Separator)); ok {
		return filepath.Join("~", rest)
	}
	return path
}

// install puts the memrc command where hooks will look for it. The app carries
// one next to its own program.
func install(app *core.App) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	bundled := filepath.Join(filepath.Dir(self), bundledName)
	if _, err := os.Stat(bundled); err != nil {
		return nil // running from source; memrc setup has to do it
	}
	if err := app.Install(bundled); err != nil {
		return err
	}
	app.PutOnPath()
	return nil
}

// ApplyAgent carries out a plan. It returns how many memories were brought in.
func (a *API) ApplyAgent(token, id string, on bool) (int, error) {
	return with(a, func(ctx context.Context, app *core.App) (int, error) {
		if err := app.Agents.Apply(ctx, token); err != nil || !on {
			return 0, err
		}
		n, err := app.Agents.Import(ctx, id)
		if err != nil {
			return 0, err
		}
		_, err = app.Agents.Check(ctx, id)
		return n, err
	})
}

// CheckAgent finds out whether an agent really uses memrc.
func (a *API) CheckAgent(id string) ([]agent.Result, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]agent.Result, error) { return app.Agents.Check(ctx, id) })
}
