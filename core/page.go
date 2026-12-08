package core

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/gitinfo"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
)

// pageKind marks inbox notes that are pages for the team.
const pageKind = "team-page"

type pageNote struct {
	Kind, Dir string
	Page      team.Page
}

// WritePage gives the team of the project in dir something to read. From a
// sandbox it has to wait, which it reports.
func (a *App) WritePage(ctx context.Context, dir string, p team.Page) (waits bool, err error) {
	if _, err := a.repoIn(ctx, dir); err != nil {
		return false, err
	}
	if err := p.Check(ctx, gitinfo.Top(ctx, dir)); err != nil {
		return false, err
	}
	if !a.DB.ReadOnly() {
		return false, a.savePage(ctx, dir, p)
	}
	body, err := json.Marshal(pageNote{pageKind, dir, p})
	if err != nil {
		return false, err
	}
	return true, inbox.Put(home.Inbox(), body)
}

func (a *App) savePage(ctx context.Context, dir string, p team.Page) error {
	r, err := a.repoIn(ctx, dir)
	if err != nil {
		return err
	}
	return a.Team.Write(ctx, r, p, gitinfo.Top(ctx, dir))
}

// takePage stores one that was written in a sandbox.
func (a *App) takePage(ctx context.Context, body []byte) error {
	var n pageNote
	if json.Unmarshal(body, &n) != nil {
		return inbox.Bad
	}
	err := a.savePage(ctx, n.Dir, n.Page)
	if err == nil || errors.Is(err, db.ErrBusy) || ctx.Err() != nil {
		return err
	}
	return inbox.Bad
}

// repoIn is what the team calls the project in dir.
func (a *App) repoIn(ctx context.Context, dir string) (team.Repo, error) {
	p, err := a.Projects.Resolve(ctx, dir)
	if err != nil {
		return team.Repo{}, err
	}
	if p == nil {
		return team.Repo{}, team.ErrNone
	}
	return a.Team.Of(ctx, p.ID)
}

// Pages is what the team of the project in dir has to read.
func (a *App) Pages(ctx context.Context, dir string) ([]team.Doc, error) {
	r, err := a.repoIn(ctx, dir)
	if err != nil {
		return nil, err
	}
	return a.Team.Docs(ctx, r)
}
