package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/core/search"
	"github.com/zriyox/memrc/core/team"
)

const (
	// teamLimit is the longest an agent has to wait for the team's server.
	teamLimit = 300 * time.Millisecond
	// adoptLimit is for the one time a repository is brought in: git has to be
	// asked twice and the server twice, which on Windows alone takes a while.
	adoptLimit = 600 * time.Millisecond
	// afterLimit is what's left alone for whoever asked: a session still has
	// its memories to put together.
	afterLimit = 200 * time.Millisecond
	// labelLimit is how long comparing memories with the code may take.
	labelLimit = 150 * time.Millisecond
	// newsLines is how much news an agent gets at once.
	newsLines = 8
)

// ShareMemory gives a memory to the team of the project in dir. It reports
// whether it's for all of them.
func (a *App) ShareMemory(ctx context.Context, ref, dir string, wide bool) (bool, error) {
	p, err := a.Projects.Resolve(ctx, dir)
	if err != nil {
		return false, err
	}
	if p == nil {
		return false, team.ErrNone
	}
	// A repository the team shares may not have been brought in yet: a session
	// only gives that a moment, and on a slow line it isn't enough. Sharing is
	// worth the wait.
	if _, err := a.Team.Of(ctx, p.ID); errors.Is(err, team.ErrNone) {
		if err := a.Team.Adopt(ctx, *p); err != nil {
			return false, err
		}
	}
	return a.Team.Share(ctx, ref, p.ID, dir, wide)
}

// CatchUp is a quick sync with the team, for when an agent is waiting. Whatever
// doesn't get done in time is for the next one.
func (a *App) CatchUp(ctx context.Context, p *project.Project) error {
	if a.DB.ReadOnly() {
		return nil
	}
	all, err := a.Team.Teams(ctx)
	if err != nil || len(all) == 0 {
		return err
	}
	if err := a.collect(ctx); err != nil {
		return err
	}
	if p != nil {
		// Bringing a repository in happens once, and everything else waits on
		// it, so it gets time of its own: as much as leaves room for the rest.
		limit := adoptLimit
		if end, ok := ctx.Deadline(); ok {
			limit = min(limit, time.Until(end)-teamLimit-afterLimit)
		}
		if limit > 0 {
			actx, stop := context.WithTimeout(ctx, limit)
			err = a.Team.Adopt(actx, *p)
			stop()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, teamLimit)
	defer cancel()
	_, syncErr := a.Team.Sync(ctx)
	if syncErr != nil {
		return errors.Join(err, syncErr)
	}
	if p != nil {
		if r, e := a.Team.Of(ctx, p.ID); e == nil {
			err = errors.Join(err, a.TeamKeys.Arrive(ctx, r))
		}
	}
	// Whoever came since gets the keys from us, if we have them.
	repos, e := a.Team.Repos(ctx)
	for _, r := range repos {
		e = errors.Join(e, a.TeamKeys.Welcome(ctx, r, nil))
	}
	return errors.Join(err, e)
}

// teamKeyNames says what keys a project's team shares, and for what. Trouble
// with keys is no reason to start without memories.
func (a *App) teamKeyNames(ctx context.Context, p *project.Project) []string {
	all, err := a.TeamKeys.List(ctx, p.ID)
	if err != nil {
		return nil
	}
	var out []string
	for _, x := range all {
		var envs []string
		for _, e := range x.Envs {
			envs = append(envs, e.Name)
		}
		s := x.Name + " (the team's; --env " + strings.Join(envs, " or ") + ")"
		if x.Locked {
			s = x.Name + " (the team's; opens once a colleague's memrc is on)"
		}
		out = append(out, s)
	}
	return out
}

// Guard locks the team's keys anew after someone has left, and gives them to
// whoever came.
func (a *App) Guard(ctx context.Context) error {
	all, err := a.Team.Repos(ctx)
	if err != nil {
		return err
	}
	members := map[string][]team.Member{}
	for _, r := range all {
		if _, ok := members[r.TeamID]; !ok {
			var m []team.Member
			if err := a.Team.Ask(ctx, r.TeamID, "GET", "/v1/members", nil, &m); err != nil {
				return err
			}
			members[r.TeamID] = m
		}
		if err := a.TeamKeys.ShutOut(ctx, r, members[r.TeamID]); err != nil {
			return err
		}
		if err := a.TeamKeys.Welcome(ctx, r, members[r.TeamID]); err != nil {
			return err
		}
	}
	return nil
}

// News is what colleagues changed since a session was last told, in words.
func (a *App) News(ctx context.Context, session string, p *project.Project) (string, error) {
	if p == nil {
		return "", nil
	}
	all, err := a.Team.News(ctx, session, p.ID)
	if err != nil || len(all) == 0 {
		return "", err
	}
	out := []string{"memrc: your team just changed this. Use memrc show only for a matching ID below."}
	for i, n := range all {
		if i == newsLines {
			out = append(out, fmt.Sprintf("and %d more", len(all)-i))
			break
		}
		line := fmt.Sprintf("m%d %s (%s)", n.Num, n.Title, n.Who)
		if n.Gone {
			line = fmt.Sprintf("no longer true, says %s: %s", n.Who, n.Title)
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n"), nil
}

// shared is what a session in a project should know about its team. It's nil
// for those without one.
func (a *App) shared(ctx context.Context, p *project.Project) (*search.Team, error) {
	teams, err := a.Team.Teams(ctx)
	if err != nil || len(teams) == 0 {
		return nil, err
	}
	all, err := a.Team.All(ctx)
	if err != nil {
		return nil, err
	}
	var r team.Repo
	if p != nil {
		if r, err = a.Team.Of(ctx, p.ID); err != nil && !errors.Is(err, team.ErrNone) {
			return nil, err
		}
	}
	docs, maps, err := a.titles(ctx, r)
	if err != nil {
		return nil, err
	}
	out := &search.Team{Docs: docs, Maps: maps, Connected: r.TeamID != "", By: map[string]string{}, Others: map[string]bool{}}
	var mine []team.Shared
	for id, x := range all {
		switch {
		case r.TeamID == x.TeamID && (x.Repo == "" || x.Repo == r.ID):
			out.By[id] = x.Who
			if x.Mine {
				out.By[id] = ""
			}
			mine = append(mine, x)
		case x.Repo == "":
			out.Others[id] = true
		}
	}
	if p != nil && p.Root != "" {
		quick, cancel := context.WithTimeout(ctx, labelLimit)
		defer cancel()
		out.Labels = a.Team.Labels(quick, p.Root, mine)
	}
	return out, nil
}

// titles lists what a project's team has to read.
func (a *App) titles(ctx context.Context, r team.Repo) (docs, maps []string, err error) {
	if r.TeamID == "" {
		return nil, nil, nil
	}
	all, err := a.Team.Docs(ctx, r)
	for _, d := range all {
		if d.Map {
			maps = append(maps, d.Title)
		} else {
			docs = append(docs, d.Title)
		}
	}
	return docs, maps, err
}

// About says who shares a memory and how it compares with the code in dir. Both
// are empty for one that's only the user's.
func (a *App) About(ctx context.Context, m memory.Memory, dir string) (who, label string, err error) {
	all, err := a.Team.All(ctx)
	if err != nil {
		return "", "", err
	}
	x, ok := all[m.ID]
	if !ok {
		return "", "", nil
	}
	who = x.Who
	if x.Mine {
		who = "you"
	}
	// Only the code it's about says anything.
	if p, err := a.Projects.Resolve(ctx, dir); err == nil && p != nil && p.ID == m.ProjectID {
		label = a.Team.Labels(ctx, dir, []team.Shared{x})[m.ID]
	}
	return who, label, nil
}
