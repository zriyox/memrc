package main

import (
	"context"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/search"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/update"
)

const pageSize = 100

// maxFound is how many search results there can be.
const maxFound = 500

// turns keeps the window from asking for too much at once. Every call may open
// a database connection of its own, and those are big.
var turns = make(chan struct{}, 4)

// API is what the window can ask for. Each method hands over to core; the rules
// are all there.
type API struct {
	mu   sync.Mutex
	app  *core.App
	file os.FileInfo // the database app has open

	clip   clipboard
	save   func(title, name string) (string, error) // asks where to save a file
	pick   func(title string) (string, error)       // asks for a folder
	emit   func(name string, data any)
	browse func(url string) error // in the user's browser
	stop   context.CancelFunc     // stops a running scan

	stopFolder context.CancelFunc // and looking through a folder

	found update.Release // the newest version there is

	adopted atomic.Int64 // how long after starting shared repositories were last looked for
	quit    func()
}

// open returns memrc's data, opening it the first time. If the file was swapped
// for another one meanwhile, it opens that.
func (a *API) open() (*core.App, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.app != nil {
		if now, err := os.Stat(a.app.DB.Path()); err == nil && os.SameFile(now, a.file) {
			return a.app, nil
		}
		// Other calls may be in the middle of something with it.
		time.AfterFunc(time.Minute, func(old *core.App) func() { return func() { old.Close() } }(a.app))
		a.app = nil
	}
	app, err := core.Open(home.Dir())
	if err != nil {
		return nil, code(err)
	}
	if a.file, err = os.Stat(app.DB.Path()); err != nil {
		app.Close()
		return nil, code(err)
	}
	a.app = app
	return app, nil
}

// with runs fn on memrc's data and turns its error into one the window knows.
func with[T any](a *API, fn func(ctx context.Context, app *core.App) (T, error)) (T, error) {
	turns <- struct{}{}
	defer func() { <-turns }()
	app, err := a.open()
	if err != nil {
		var zero T
		return zero, err
	}
	out, err := fn(context.Background(), app)
	return out, code(err)
}

func do(a *API, fn func(ctx context.Context, app *core.App) error) error {
	_, err := with(a, func(ctx context.Context, app *core.App) (struct{}, error) { return struct{}{}, fn(ctx, app) })
	return err
}

// Version changes whenever anything worth showing does. The window asks every
// couple of seconds.
func (a *API) Version() (string, error) {
	return with(a, func(ctx context.Context, app *core.App) (string, error) {
		if _, err := app.Sync(ctx); err != nil {
			logProblem("sync", err)
		}
		return app.Version(ctx)
	})
}

// Home is what the home screen shows.
func (a *API) Home() (homeView, error) {
	return with(a, func(ctx context.Context, app *core.App) (v homeView, err error) {
		names, err := projectNames(ctx, app)
		if err != nil {
			return v, err
		}
		latest, err := app.Memories.List(ctx, memory.Filter{Limit: 7})
		if err != nil {
			return v, err
		}
		v.Latest = memoryRows(latest, names)
		shared := teamHas(ctx, app)
		for i := range v.Latest {
			v.Latest[i].Team = shared[v.Latest[i].ID]
		}
		stats, err := app.Memories.Stats(ctx)
		if err != nil {
			return v, err
		}
		v.Total, v.Week, v.Used = stats.Total, stats.NewThisWeek, stats.UsedThisWeek
		keys, err := app.Secrets.List(ctx)
		if err != nil {
			return v, err
		}
		v.Keys = []keyFull{}
		for _, x := range keys[:min(len(keys), 3)] {
			full, err := fullKey(ctx, app, x)
			if err != nil {
				return v, err
			}
			v.Keys = append(v.Keys, full)
		}
		v.Agents, err = agentRows(ctx, app)
		return v, err
	})
}

// Memories lists memories. scope is empty for all, "global", or a project's ID.
// personal leaves out what a team shares: that's on the team's page.
func (a *API) Memories(q, scope, cursor string, personal bool) (page[memoryRow], error) {
	return with(a, func(ctx context.Context, app *core.App) (page[memoryRow], error) {
		from, _ := strconv.Atoi(cursor)
		from = max(from, 0)
		all, err := findMemories(ctx, app, q, scope, from, personal)
		if err != nil {
			return page[memoryRow]{}, err
		}
		names, err := projectNames(ctx, app)
		if err != nil {
			return page[memoryRow]{}, err
		}
		p := page[memoryRow]{Items: memoryRows(all[:min(len(all), pageSize)], names)}
		shared := teamHas(ctx, app)
		for i := range p.Items {
			p.Items[i].Team = shared[p.Items[i].ID]
		}
		if len(all) > pageSize {
			p.Next = strconv.Itoa(from + pageSize)
		}
		return p, nil
	})
}

// foundRow is a memory, and why it was found.
type foundRow struct {
	memoryRow
	search.View
}

// found is what a search came up with.
type found[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

// Find looks for memories.
func (a *API) Find(q string) (found[foundRow], error) {
	return with(a, func(ctx context.Context, app *core.App) (found[foundRow], error) {
		out := found[foundRow]{Items: []foundRow{}}
		all, err := app.Search.Look(ctx, q, maxFound)
		if err != nil {
			return out, err
		}
		names, err := projectNames(ctx, app)
		for _, f := range all[:min(len(all), pageSize)] {
			out.Items = append(out.Items, foundRow{rowForMemory(f.Memory, names), f.View})
		}
		shared := teamHas(ctx, app)
		for i := range out.Items {
			out.Items[i].Team = shared[out.Items[i].ID]
		}
		out.Total = len(all)
		return out, err
	})
}

// findMemories returns a page of memories, and one more if there are more.
func findMemories(ctx context.Context, app *core.App, q, scope string, from int, personal bool) ([]memory.Memory, error) {
	f := memory.Filter{Global: scope == "global", Skip: from, Limit: pageSize + 1, Personal: personal}
	if scope != "" && !f.Global {
		f.ProjectID, f.Only = scope, true
	}
	if q == "" {
		return app.Memories.List(ctx, f)
	}
	hits, err := app.Search.Find(ctx, q, "", maxFound)
	if err != nil {
		return nil, err
	}
	var shared map[string]bool
	if personal {
		shared = teamHas(ctx, app)
	}
	var all []memory.Memory
	for _, h := range hits {
		if f.Global && h.Memory.ProjectID != "" || f.Only && h.Memory.ProjectID != scope || shared[h.Memory.ID] {
			continue
		}
		all = append(all, h.Memory)
	}
	return all[min(from, len(all)):], nil
}

// Projects lists the projects that have memories, the biggest first. personal
// counts only those no team shares.
func (a *API) Projects(personal bool) ([]projectRow, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]projectRow, error) { return projectRows(ctx, app, personal) })
}

// Memory returns one memory in full.
func (a *API) Memory(id string) (memoryFull, error) {
	return with(a, func(ctx context.Context, app *core.App) (memoryFull, error) { return fullMemory(ctx, app, id) })
}

// SaveMemory changes a memory's words. rev is the one the window has seen.
func (a *API) SaveMemory(id, rev, title, body string) (memoryFull, error) {
	return with(a, func(ctx context.Context, app *core.App) (memoryFull, error) {
		if _, err := app.Memories.Edit(ctx, id, rev, title, body, "you"); err != nil {
			return memoryFull{}, err
		}
		return fullMemory(ctx, app, id)
	})
}

// ArchiveMemory puts a memory away.
func (a *API) ArchiveMemory(id string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		_, err := app.Memories.Archive(ctx, id, "you")
		return err
	})
}

// SetScope moves a memory. scope is "global" or a project's ID.
func (a *API) SetScope(id, scope string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		if scope == "global" {
			scope = ""
		}
		_, err := app.Memories.SetScope(ctx, id, scope, "you")
		return err
	})
}

// Pin keeps a global memory in view, or stops doing so.
func (a *API) Pin(id string, on bool) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		_, err := app.Memories.Pin(ctx, id, on, "you")
		return err
	})
}

// Uses lists the memories AIs have read lately.
func (a *API) Uses() ([]useRow, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]useRow, error) {
		all, err := app.Memories.Uses(ctx, pageSize)
		out := []useRow{}
		shared := teamHas(ctx, app)
		for _, u := range all {
			out = append(out, useRow{u.MemoryID, u.Title, u.Agent, u.Project, u.Times, u.At, shared[u.MemoryID]})
		}
		return out, err
	})
}

// Events lists what changed, newest first.
func (a *API) Events(cursor string) (page[eventRow], error) {
	return with(a, func(ctx context.Context, app *core.App) (p page[eventRow], err error) {
		before, _ := strconv.ParseInt(cursor, 10, 64)
		events, err := app.Events.Page(ctx, before, pageSize)
		if err != nil {
			return p, err
		}
		names, err := projectNames(ctx, app)
		if err != nil {
			return p, err
		}
		p.Items = []eventRow{}
		shared := teamHas(ctx, app)
		for _, e := range events {
			r, err := rowForEvent(ctx, app, e, names)
			if err != nil {
				return p, err
			}
			r.Team = e.MemoryID != "" && shared[e.MemoryID]
			p.Items = append(p.Items, r)
		}
		if len(events) == pageSize {
			p.Next = strconv.FormatInt(events[len(events)-1].ID, 10)
		}
		return p, nil
	})
}

// Undo takes a change back, or brings it back if it's undone.
func (a *API) Undo(id int64) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		e, err := event.Get(ctx, app.DB.Read(), id)
		if err != nil {
			return err
		}
		last, _, err := app.Events.Last(ctx, e)
		if err != nil {
			return err
		}
		_, err = app.Memories.Undo(ctx, last.ID, "you")
		return err
	})
}

// gitHub is where memrc lives.
const gitHub = "https://github.com/zriyox/memrc"

// OpenGitHub shows it in the browser. The window itself never goes online.
func (a *API) OpenGitHub() error { return code(a.browse(gitHub)) }

// Settings are the few things people can set.
func (a *API) Settings() (settings, error) {
	return with(a, func(ctx context.Context, app *core.App) (s settings, err error) {
		for key, to := range map[string]*string{"lang": &s.Lang, "theme": &s.Theme, "recovery": &s.Recovery, "welcome": &s.Welcome} {
			if *to, err = app.Setting(ctx, key); err != nil {
				return s, err
			}
		}
		return s, nil
	})
}

// SaveSetting changes one of them.
func (a *API) SaveSetting(key, value string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		switch key {
		case "lang", "theme", "welcome", "update":
			return app.SaveSetting(ctx, key, value)
		}
		return errUnknownSetting
	})
}
