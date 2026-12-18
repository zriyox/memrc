package main

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/commit"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/gitinfo"
)

// shelf is what a team shares about one project. One without a name is for all
// of them.
type shelf struct {
	Project  string `json:"project"`
	Name     string `json:"name"`
	Team     string `json:"team"`
	Docs     []leaf `json:"docs"`
	Maps     []leaf `json:"maps"`
	Memories []leaf `json:"memories"`
	Keys     []leaf `json:"keys"`
}

// leaf is a line in the contents.
type leaf struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`  // of a key: ssh, db or api
	Stale string `json:"stale"` // stale or absent, if the code says so
	By    string `json:"by"`    // who wrote it, their ID in the team
	// Pending is a memory shared here that the team's server doesn't have yet.
	Pending bool `json:"pending"`
}

// docView is a document.
type docView struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Project string `json:"project"` // its ID
	Map     bool   `json:"map"`
	Who     string `json:"who"`
	At      int64  `json:"at"`
	Rev     int64  `json:"rev"`
	Stale   string `json:"stale"`
	Commit  string `json:"commit"`
	Branch  string `json:"branch"` // the one checked out, if the code differs
}

// noteView is a memory the team shares.
type noteView struct {
	memoryFull
	Who    string `json:"who"`
	Mine   bool   `json:"mine"`
	Stale  string `json:"stale"`
	Commit string `json:"commit"`
	Branch string `json:"branch"`
	Wrote  string `json:"wrote"` // what we wrote, if someone was faster
}

// Shelves is everything the user's teams share with them.
func (a *API) Shelves() ([]shelf, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]shelf, error) { return listShelves(ctx, app, true) })
}

// listShelves lists what teams share. stale says whether map pages are also
// compared with the code in their repository.
func listShelves(ctx context.Context, app *core.App, stale bool) ([]shelf, error) {
	repos, err := app.Team.Repos(ctx)
	if err != nil {
		return nil, err
	}
	shared, err := app.Team.All(ctx)
	if err != nil {
		return nil, err
	}
	all, err := app.Memories.List(ctx, memory.Filter{})
	if err != nil {
		return nil, err
	}
	out, err := fillShelves(ctx, app, repos, all, shared, stale)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(out, func(a, b shelf) int { return strings.Compare(a.Name, b.Name) })
	teams, err := app.Team.Teams(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range teams {
		if s := wideShelf(t, all, shared); len(s.Memories) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// fillShelves fills each repository's shelf, a few at a time. Asking git about
// one repository says nothing about another.
func fillShelves(ctx context.Context, app *core.App, repos []team.Repo, all []memory.Memory, shared map[string]team.Shared, stale bool) ([]shelf, error) {
	out := make([]shelf, len(repos))
	if len(repos) == 0 {
		return out, nil
	}
	jobs := make(chan int)
	errs := make(chan error, len(repos))
	var wg sync.WaitGroup
	for range min(4, len(repos)) {
		wg.Go(func() {
			for i := range jobs {
				s, err := fillShelf(ctx, app, repos[i], all, shared, stale)
				if err != nil {
					errs <- err
					continue
				}
				out[i] = s
			}
		})
	}
	for i := range repos {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(errs)
	for err := range errs {
		return nil, err
	}
	return out, nil
}

func emptyShelf(project, name, teamID string) shelf {
	return shelf{project, name, teamID, []leaf{}, []leaf{}, []leaf{}, []leaf{}}
}

func fillShelf(ctx context.Context, app *core.App, r team.Repo, all []memory.Memory, shared map[string]team.Shared, stale bool) (shelf, error) {
	p, err := app.Projects.Get(ctx, r.ProjectID)
	if err != nil {
		return shelf{}, err
	}
	s := emptyShelf(r.ProjectID, p.Name, r.TeamID)
	docs, err := app.Team.Docs(ctx, r)
	if err != nil {
		return s, err
	}
	var states map[string]commit.State
	if stale {
		states = app.Team.DocLabels(ctx, docs, p.Root)
	}
	for _, d := range docs {
		x := leaf{ID: d.ID, Title: d.Title, By: d.Author}
		if d.Map {
			if stale {
				x.Stale = staleness(states[d.ID])
			}
			s.Maps = append(s.Maps, x)
		} else {
			s.Docs = append(s.Docs, x)
		}
	}
	for _, m := range all {
		if x, ok := shared[m.ID]; ok && x.TeamID == r.TeamID && x.Repo == r.ID {
			s.Memories = append(s.Memories, leaf{ID: m.ID, Title: m.Title, By: x.Author, Pending: !x.Sent})
		}
	}
	keys, err := app.TeamKeys.List(ctx, r.ProjectID)
	if err != nil {
		return s, err
	}
	for _, k := range keys {
		s.Keys = append(s.Keys, leaf{ID: k.ID, Title: k.Name, Kind: k.Group, By: k.Author})
	}
	return s, nil
}

func wideShelf(t team.Team, all []memory.Memory, shared map[string]team.Shared) shelf {
	s := emptyShelf("", "", t.ID)
	for _, m := range all {
		if x, ok := shared[m.ID]; ok && x.TeamID == t.ID && x.Repo == "" {
			s.Memories = append(s.Memories, leaf{ID: m.ID, Title: m.Title, By: x.Author, Pending: !x.Sent})
		}
	}
	return s
}

func staleness(s commit.State) string {
	if s == commit.Fresh {
		return ""
	}
	return string(s)
}

// TeamDoc is one document.
func (a *API) TeamDoc(id string) (docView, error) {
	return with(a, func(ctx context.Context, app *core.App) (docView, error) {
		d, err := app.Team.Doc(ctx, id)
		if err != nil {
			return docView{}, err
		}
		return viewDoc(ctx, app, d)
	})
}

func viewDoc(ctx context.Context, app *core.App, d team.Doc) (docView, error) {
	p, err := app.Projects.Get(ctx, d.Repo.ProjectID)
	if err != nil {
		return docView{}, err
	}
	v := docView{d.ID, d.Title, d.Body, p.ID, d.Map, d.Who, d.At, d.Rev, staleness(app.Team.Label(ctx, d, p.Root)), "", ""}
	if d.Mark != nil {
		v.Commit = abbreviated(d.Mark.Commit)
	}
	if v.Stale != "" {
		v.Branch = gitinfo.Branch(ctx, p.Root)
	}
	return v, nil
}

func abbreviated(commit string) string { return commit[:min(len(commit), 7)] }

// SaveDoc writes a document. An empty ID makes a new one.
func (a *API) SaveDoc(id, projectID string, rev int64, title, body string) (docView, error) {
	return with(a, func(ctx context.Context, app *core.App) (docView, error) {
		p, err := app.Projects.Get(ctx, projectID)
		if err != nil {
			return docView{}, err
		}
		d := team.Doc{}
		if id != "" {
			if d, err = app.Team.Doc(ctx, id); err != nil {
				return docView{}, err
			}
		} else if d.Repo, err = app.Team.Of(ctx, projectID); err != nil {
			return docView{}, err
		}
		d.Title, d.Body, d.Rev = strings.TrimSpace(title), body, rev
		if d, err = app.Team.SaveDoc(ctx, d, p.Root, ""); err != nil {
			return docView{}, err
		}
		return viewDoc(ctx, app, d)
	})
}

// RemoveDoc takes a document away.
func (a *API) RemoveDoc(id string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		d, err := app.Team.Doc(ctx, id)
		if err != nil {
			return err
		}
		return app.Team.RemoveDoc(ctx, d)
	})
}

// TeamNote is a memory the team shares.
func (a *API) TeamNote(id string) (noteView, error) {
	return with(a, func(ctx context.Context, app *core.App) (v noteView, err error) {
		if v.memoryFull, err = fullMemory(ctx, app, id); err != nil {
			return v, err
		}
		all, err := app.Team.All(ctx)
		if err != nil {
			return v, err
		}
		x := all[id]
		v.Who, v.Mine = x.Who, x.Mine
		if p, err := app.Projects.Get(ctx, v.ProjectID); err == nil && p.Root != "" {
			v.Stale, v.Commit = app.Team.State(ctx, p.Root, x)
			if v.Stale != "" {
				v.Branch = gitinfo.Branch(ctx, p.Root)
			}
		}
		conflicts, err := app.Team.Conflicts(ctx)
		for _, c := range conflicts {
			if c.MemoryID == id {
				v.Wrote = strings.TrimSpace(c.Mine.Title + "\n\n" + c.Mine.Body)
			}
		}
		return v, err
	})
}

// Settle takes what we wrote after all, or forgets it.
func (a *API) Settle(id string, mine bool) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		if err := app.Team.Settle(ctx, id, mine); err != nil {
			return err
		}
		return app.CatchUp(ctx, nil)
	})
}
