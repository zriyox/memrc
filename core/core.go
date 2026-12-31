// Package core puts the parts of memrc together.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zriyox/memrc/core/agent"
	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/core/search"
	"github.com/zriyox/memrc/core/secret"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
)

const backupsKept = 7

// App is an open memrc.
type App struct {
	Home     string
	DB       *db.DB
	Projects *project.Service
	Memories *memory.Service
	Events   *event.Service
	Search   *search.Service
	Agents   *agent.Service
	Secrets  *secret.Service
	Team     *team.Service
	TeamKeys *secret.TeamKeys
}

// Open opens memrc's data in the given folder, creating it the first time.
func Open(dir string) (*App, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("can't tell where your home folder is; set MEMRC_HOME")
	}
	d, err := db.Open(filepath.Join(dir, "memrc.db"))
	if err != nil {
		return nil, err
	}
	memories, projects := memory.New(d), project.New(d)
	a := &App{
		Home: dir, DB: d, Projects: projects, Memories: memories, Events: event.New(d),
		Search: search.New(d, memories), Agents: agent.New(d, dir, memories, projects),
		Secrets: secret.New(d), Team: team.New(d, projects),
	}
	a.TeamKeys = secret.NewTeamKeys(a.Secrets, a.Team)
	memories.Share = func(ctx context.Context, d memory.Draft, m memory.Memory) {
		// It's saved either way. There's nobody to tell if it can't be shared.
		_, _ = a.ShareMemory(ctx, m.ID, d.Dir, d.Team == memory.ForTeam)
	}
	return a, nil
}

// Close releases everything.
func (a *App) Close() error { return a.DB.Close() }

// Sync brings in what was saved elsewhere since last time.
func (a *App) Sync(ctx context.Context) (memory.PullReport, error) {
	if a.DB.ReadOnly() {
		return memory.PullReport{}, nil
	}
	if missing, err := a.Memories.Unindexed(ctx); err != nil {
		return memory.PullReport{}, err
	} else if missing != 0 {
		if _, err := a.Memories.Reindex(ctx); err != nil {
			return memory.PullReport{}, err
		}
	}
	if err := a.collect(ctx); err != nil {
		return memory.PullReport{}, err
	}
	return a.Memories.Pull(ctx)
}

// Collect stores what sandboxed agents left behind, when the database can be
// written.
func (a *App) Collect(ctx context.Context) error {
	if a.DB.ReadOnly() {
		return nil
	}
	return a.collect(ctx)
}

// collect stores what sandboxed agents left behind.
func (a *App) collect(ctx context.Context) error {
	return inbox.Each(home.Inbox(), func(body []byte) error {
		var n struct{ Kind string }
		if json.Unmarshal(body, &n) == nil {
			switch n.Kind {
			case secret.NoteKind, secret.SaveKind:
				return a.Secrets.Take(ctx, body)
			case secret.TeamNoteKind:
				return a.TeamKeys.Take(ctx, body)
			case pageKind:
				return a.takePage(ctx, body)
			}
		}
		return a.Memories.Take(ctx, body)
	})
}

// Tidy makes the daily backup and readable copy. Call it after a write.
func (a *App) Tidy(ctx context.Context) error {
	made, err := a.DB.BackupDaily(ctx, a.BackupDir(), backupsKept)
	if err != nil || !made {
		return err
	}
	_, err = a.Export(ctx)
	return err
}

// BackupDir is where daily backups go.
func (a *App) BackupDir() string { return filepath.Join(a.Home, "backup") }

// ExportDir is where the readable copy goes.
func (a *App) ExportDir() string { return filepath.Join(a.Home, "markdown") }

// Startup is what a new session in a project starts with. command is how the
// agent should call memrc.
func (a *App) Startup(ctx context.Context, p *project.Project, command string) (search.Brief, error) {
	// Trouble with keys is no reason to start without memories.
	all, _ := a.Secrets.List(ctx)
	if p != nil { // the ones for this project first
		here := func(x secret.Secret) bool { return slices.Contains(x.Projects, p.Name) }
		slices.SortStableFunc(all, func(x, y secret.Secret) int {
			switch {
			case here(x) == here(y):
				return 0
			case here(x):
				return -1
			}
			return 1
		})
	}
	var keys []string
	for _, x := range all {
		var names []string
		for _, param := range x.Params {
			names = append(names, param.Name)
		}
		keys = append(keys, x.Name+" ("+strings.Join(names, ", ")+")")
	}
	if p != nil {
		keys = append(a.teamKeyNames(ctx, p), keys...)
	}
	shared, err := a.shared(ctx, p)
	if err != nil {
		return search.Brief{}, err
	}
	return a.Search.Startup(ctx, p, command, keys, shared)
}
