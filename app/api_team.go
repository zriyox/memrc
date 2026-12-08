package main

import (
	"context"
	"os"
	"os/user"
	"slices"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/gitinfo"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/teamapi"
)

// teamWait is how long the window waits for a team's server.
const teamWait = 10 * time.Second

// teamView is one team, as the window shows it.
type teamView struct {
	ID      string       `json:"id"`
	URL     string       `json:"url"`
	Me      string       `json:"me"`
	Admin   bool         `json:"admin"`
	Trouble string       `json:"trouble"` // an error code, empty if all's well
	Members []memberView `json:"members"`
	Repos   []repoView   `json:"repos"`
	Orgs    []string     `json:"orgs"` // only the admin is told
}

type memberView struct {
	ID     string `json:"id"`
	Name   string `json:"name"` // what the team calls them
	Git    string `json:"git"`  // what their commits say
	Admin  bool   `json:"admin"`
	Online bool   `json:"online"`
	Seen   int64  `json:"seen"`
}

type repoView struct {
	Project string `json:"project"` // an ID here, empty if we don't have it
	ID      string `json:"id"`
	Name    string `json:"name"`
}

// choiceView is a project that could be shared.
type choiceView struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Repo    string `json:"repo"`
	Known   bool   `json:"known"` // colleagues share it already
	Why     string `json:"why"`   // why it can't be: an error code
}

// lookView is what's at an address.
type lookView struct {
	Password bool         `json:"password"` // it takes one, and we don't have it
	Name     string       `json:"name"`     // what git calls the user
	Choices  []choiceView `json:"choices"`
}

// watchTeams keeps the window up to date with colleagues. Without a team it
// never goes online.
func (a *API) watchTeams() {
	app, err := a.open()
	if err != nil {
		return
	}
	a.adopt(app, true)
	app.Team.Watch(context.Background(), func() {
		a.emit("changed", nil)
		a.adopt(app, false)
		ctx, cancel := context.WithTimeout(context.Background(), teamWait)
		defer cancel()
		if err := app.Guard(ctx); err != nil {
			logProblem("team", err)
		}
	})
}

// Teams lists the teams the user is in.
func (a *API) Teams() ([]teamView, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]teamView, error) {
		out := []teamView{}
		all, err := app.Team.Teams(ctx)
		if err != nil {
			return out, err
		}
		for _, t := range all {
			v, err := viewTeam(ctx, app, t)
			if err != nil {
				return out, err
			}
			out = append(out, v)
		}
		return out, nil
	})
}

func viewTeam(ctx context.Context, app *core.App, t team.Team) (teamView, error) {
	v := teamView{ID: t.ID, URL: t.URL, Me: t.MemberID, Members: []memberView{}, Repos: []repoView{}, Orgs: []string{}}
	mine, err := app.Team.Repos(ctx)
	if err != nil {
		return v, err
	}
	for _, r := range mine {
		if r.TeamID == t.ID {
			v.Repos = append(v.Repos, repoView{r.ProjectID, r.ID, r.Name})
		}
	}
	ctx, cancel := context.WithTimeout(ctx, teamWait)
	defer cancel()
	var members []team.Member
	if err := app.Team.Ask(ctx, t.ID, "GET", "/v1/members", nil, &members); err != nil {
		v.Trouble = code(err).Error()
		return v, nil
	}
	for _, m := range members {
		x := memberView{m.ID, m.Note, m.Name, m.Admin, m.Online, m.Seen}
		if x.Name == "" {
			x.Name = m.Name
		}
		v.Members = append(v.Members, x)
		v.Admin = v.Admin || m.Admin && m.ID == t.MemberID
	}
	if !v.Admin {
		return v, nil
	}
	var all struct {
		Repos []teamapi.Repo `json:"repos"`
		Orgs  []string       `json:"orgs"`
	}
	if err := app.Team.Ask(ctx, t.ID, "GET", "/v1/repos", nil, &all); err != nil {
		return v, err
	}
	v.Orgs = all.Orgs
	for _, r := range all.Repos {
		if !slices.ContainsFunc(v.Repos, func(x repoView) bool { return x.ID == r.ID }) {
			v.Repos = append(v.Repos, repoView{"", r.ID, r.Name})
		}
	}
	return v, nil
}

// LookAtTeam says what's at an address, before joining. The names of projects
// stay here.
func (a *API) LookAtTeam(line, password string) (lookView, error) {
	return with(a, func(ctx context.Context, app *core.App) (lookView, error) {
		v := lookView{Name: gitName(ctx), Choices: []choiceView{}}
		at, err := teamapi.ParseAddress(line)
		if err != nil {
			return v, err
		}
		if password == "" {
			password = at.Password
		}
		ctx, cancel := context.WithTimeout(ctx, teamWait)
		defer cancel()
		c := teamapi.NewClient(at.URL, at.Cert, "")
		defer c.Close()
		var hello teamapi.Hello
		if err := c.Do(ctx, "GET", "/v1/hello", nil, &hello); err != nil {
			return v, err
		}
		if v.Password = hello.Password && password == ""; v.Password {
			return v, nil
		}
		here, err := projectsHere(ctx, app)
		if err != nil {
			return v, err
		}
		all, err := app.Team.Choices(ctx, func(in teamapi.Known) (out teamapi.KnownRepos, err error) {
			in.Password = password
			return out, c.Do(ctx, "POST", "/v1/known", in, &out)
		}, here)
		for _, x := range all {
			v.Choices = append(v.Choices, choiceFor(x))
		}
		return v, err
	})
}

func choiceFor(x team.Choice) choiceView {
	v := choiceView{Project: x.Project.ID, Name: x.Project.Name, Repo: x.Name, Known: x.Known}
	if x.Why != nil {
		v.Why = code(x.Why).Error()
	}
	return v
}

func gitName(ctx context.Context) string {
	if n := gitinfo.Name(ctx, home.User()); n != "" {
		return n
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

// projectsHere lists the projects AIs worked in that are still on this computer.
func projectsHere(ctx context.Context, app *core.App) ([]project.Project, error) {
	all, err := app.Projects.List(ctx)
	return slices.DeleteFunc(all, func(p project.Project) bool {
		_, err := os.Stat(p.Root)
		return p.Root == "" || err != nil
	}), err
}

// JoinTeam joins the team at an address and shares some projects with it.
func (a *API) JoinTeam(line, password, name, note string, projects, orgs []string) (string, error) {
	return with(a, func(ctx context.Context, app *core.App) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*teamWait)
		defer cancel()
		t, err := app.Team.Join(ctx, line, name, note, password)
		if err != nil {
			return "", err
		}
		for _, org := range orgs {
			if err := app.Team.Ask(ctx, t.ID, "PUT", "/v1/orgs/"+org, nil, nil); err != nil {
				return t.ID, err
			}
		}
		for _, id := range projects {
			if err := bindProject(ctx, app, t.ID, id); err != nil {
				return t.ID, err
			}
		}
		// What the team shares already needs no picking: it's simply there.
		if all, hereErr := projectsHere(ctx, app); hereErr == nil {
			if _, err := app.Team.AdoptAll(ctx, all); err != nil {
				logProblem("team", err)
			}
		}
		_, err = app.Team.Sync(ctx)
		return t.ID, err
	})
}

// adoptEvery is how often the app looks for repositories the team shares that
// this computer has and hasn't brought in. An agent starting a session in one
// does that too, but only has a moment for it.
const adoptEvery = 10 * time.Minute

var appBegan = time.Now()

func (a *API) adopt(app *core.App, now bool) {
	// Counted from when the app started, which a clock being set can't move.
	last, at := a.adopted.Load(), int64(time.Since(appBegan))+1
	if !now && last != 0 && time.Duration(at-last) < adoptEvery {
		return
	}
	if !a.adopted.CompareAndSwap(last, at) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*teamWait)
	defer cancel()
	all, err := projectsHere(ctx, app)
	if err != nil {
		a.adopted.CompareAndSwap(at, last) // that wasn't a look; the next change may try
		return
	}
	n, err := app.Team.AdoptAll(ctx, all)
	if err != nil {
		logProblem("team", err)
		a.adopted.CompareAndSwap(at, last)
	}
	if n > 0 {
		if _, err := app.Team.Sync(ctx); err != nil {
			logProblem("team", err)
		}
		a.emit("changed", nil)
	}
}

func bindProject(ctx context.Context, app *core.App, teamID, projectID string) error {
	p, err := app.Projects.Get(ctx, projectID)
	if err != nil {
		return err
	}
	return app.Team.Bind(ctx, teamID, p)
}

// LeaveTeam leaves one.
func (a *API) LeaveTeam(id string) error {
	return do(a, func(ctx context.Context, app *core.App) error { return app.Team.Leave(ctx, id) })
}

// UnlockTeam tells a team the new password.
func (a *API) UnlockTeam(id, password string) error {
	return do(a, func(ctx context.Context, app *core.App) error { return app.Team.Unlock(ctx, id, password) })
}

// BindProject shares a project, or stops sharing it.
func (a *API) BindProject(teamID, projectID string, on bool) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		if !on {
			return app.Team.Unbind(ctx, projectID)
		}
		if err := bindProject(ctx, app, teamID, projectID); err != nil {
			return err
		}
		_, err := app.Team.Sync(ctx)
		return err
	})
}

// BindOrg shares an organization's projects, or stops doing so.
func (a *API) BindOrg(teamID, name string, on bool) error {
	method := "PUT"
	if !on {
		method = "DELETE"
	}
	return a.askTeam(teamID, method, "/v1/orgs/"+name, nil)
}

// NameMember changes what the team calls someone, for everyone.
func (a *API) NameMember(teamID, member, note string) error {
	return a.askTeam(teamID, "PUT", "/v1/members/"+member, map[string]string{"note": note})
}

// RemoveMember shuts someone out, and locks the team's keys anew.
func (a *API) RemoveMember(teamID, member string) error {
	if err := a.askTeam(teamID, "DELETE", "/v1/members/"+member, nil); err != nil {
		return err
	}
	return do(a, func(ctx context.Context, app *core.App) error { return app.Guard(ctx) })
}

// HandOver makes someone else the admin.
func (a *API) HandOver(teamID, member string) error {
	return a.askTeam(teamID, "PUT", "/v1/admin/"+member, nil)
}

func (a *API) askTeam(teamID, method, path string, in any) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		ctx, cancel := context.WithTimeout(ctx, teamWait)
		defer cancel()
		return app.Team.Ask(ctx, teamID, method, path, in, nil)
	})
}

// ShareMemory gives a memory to colleagues, or takes it back.
func (a *API) ShareMemory(id string, on bool) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		if !on {
			return app.Team.Unshare(ctx, id)
		}
		m, err := app.Memories.Get(ctx, id)
		if err != nil {
			return err
		}
		p, err := app.Projects.Get(ctx, m.ProjectID)
		if err != nil {
			return err
		}
		if _, err := app.Team.Share(ctx, id, p.ID, p.Root, false); err != nil {
			return err
		}
		_, err = app.Team.Sync(ctx)
		return err
	})
}
