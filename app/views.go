package main

import (
	"context"
	"sort"
	"strings"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/agent"
	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/secret"
)

// What the window gets to see. frontend/src/api/types.ts has the other half.

type page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next"`
}

type homeView struct {
	Latest []memoryRow `json:"latest"`
	Keys   []keyFull   `json:"keys"`
	Agents []agentRow  `json:"agents"`
	Total  int         `json:"total"`
	Week   int         `json:"week"`
	Used   int         `json:"used"`
}

type memoryRow struct {
	ID        string `json:"id"`
	Ref       string `json:"ref"`
	Title     string `json:"title"`
	Project   string `json:"project"` // its name, empty for global
	ProjectID string `json:"projectId"`
	Kind      string `json:"kind"`
	State     string `json:"state"`
	Pinned    bool   `json:"pinned"`
	At        int64  `json:"at"`
	Team      bool   `json:"team"` // colleagues have it too
}

type memoryFull struct {
	memoryRow
	Summary  string `json:"summary"`
	Body     string `json:"body"`
	Quote    string `json:"quote"`
	Agent    string `json:"agent"`
	Rev      string `json:"rev"`
	ReadOnly bool   `json:"readOnly"` // Claude's copy is the one that counts
	Home     string `json:"home"`     // where it would go back to from global
}

type projectRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type useRow struct {
	Memory  string `json:"memory"` // an ID
	Title   string `json:"title"`
	Agent   string `json:"agent"` // empty if nobody knows
	Project string `json:"project"`
	Times   int64  `json:"times"`
	At      int64  `json:"at"`
	Team    bool   `json:"team"` // colleagues have that memory too
}

type eventRow struct {
	ID      int64  `json:"id"`
	At      int64  `json:"at"`
	Kind    string `json:"kind"`
	Memory  string `json:"memory"` // an ID, empty if it's about something else
	Title   string `json:"title"`
	Project string `json:"project"`
	Actor   string `json:"actor"`
	Note    string `json:"note"`
	Undo    string `json:"undo"` // yes, later, done or no
	Team    bool   `json:"team"` // it's about a memory colleagues have too
}

type keyRow struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Agents []string `json:"agents"`
	LastAt int64    `json:"lastAt"`
	Note   string   `json:"note"`  // what it was last used for
	Words  string   `json:"words"` // what else it can be found by
	Kind   string   `json:"kind"`  // ssh, db or api
}

type keyFull struct {
	keyRow
	Params []keyParam `json:"params"`
	Uses   []keyUse   `json:"uses"`
}

type keyParam struct {
	Name      string   `json:"name"`
	Secret    bool     `json:"secret"`
	Plain     string   `json:"plain"`
	Shared    []string `json:"shared"`
	CanRevert bool     `json:"canRevert"`
}

type keyUse struct {
	At       int64    `json:"at"`
	Agent    string   `json:"agent"`
	Note     string   `json:"note"`
	Project  string   `json:"project"`
	Params   []string `json:"params"`
	Times    int64    `json:"times"`
	Old      bool     `json:"old"`
	Replaced bool     `json:"replaced"` // the line that says it was; note is how many files changed
}

type agentRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

type settings struct {
	Lang     string `json:"lang"`
	Theme    string `json:"theme"`
	Recovery string `json:"recovery"` // "done" once the recovery code has been saved
	Welcome  string `json:"welcome"`  // how far a new user got: a step, or "done"
}

func projectNames(ctx context.Context, app *core.App) (map[string]string, error) {
	all, err := app.Projects.List(ctx)
	names := map[string]string{}
	for _, p := range all {
		names[p.ID] = p.Name
	}
	return names, err
}

func projectRows(ctx context.Context, app *core.App, personal bool) ([]projectRow, error) {
	names, err := projectNames(ctx, app)
	if err != nil {
		return nil, err
	}
	counts, err := app.Memories.CountByProject(ctx, personal)
	if err != nil {
		return nil, err
	}
	out := []projectRow{}
	for id, n := range counts {
		if id != "" {
			out = append(out, projectRow{id, names[id], n})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func rowForMemory(m memory.Memory, names map[string]string) memoryRow {
	return memoryRow{m.ID, m.Ref(), m.Title, names[m.ProjectID], m.ProjectID, m.Kind, m.State, m.Pinned, m.UpdatedAt, false}
}

// teamHas says which memories the team shares. Not knowing is no reason to
// show nothing, so trouble just means no marks.
func teamHas(ctx context.Context, app *core.App) map[string]bool {
	out := map[string]bool{}
	all, err := app.Team.All(ctx)
	if err != nil {
		return out
	}
	for id := range all {
		out[id] = true
	}
	return out
}

func memoryRows(all []memory.Memory, names map[string]string) []memoryRow {
	out := []memoryRow{}
	for _, m := range all {
		out = append(out, rowForMemory(m, names))
	}
	return out
}

func fullMemory(ctx context.Context, app *core.App, id string) (memoryFull, error) {
	m, err := app.Memories.Get(ctx, id)
	if err != nil {
		return memoryFull{}, err
	}
	names, err := projectNames(ctx, app)
	if err != nil {
		return memoryFull{}, err
	}
	managed, err := app.Memories.ClaudeManages(ctx, m.ID)
	if err != nil {
		return memoryFull{}, err
	}
	home, err := app.Memories.CameFrom(ctx, m.ID)
	row := rowForMemory(m, names)
	row.Team = teamHas(ctx, app)[m.ID]
	return memoryFull{row, m.Summary, m.Body, m.Quote, m.Agent, m.Rev(), managed, home}, err
}

func rowForEvent(ctx context.Context, app *core.App, e event.Event, names map[string]string) (eventRow, error) {
	r := eventRow{ID: e.ID, At: e.At, Kind: e.Kind, Memory: e.MemoryID, Actor: e.Actor, Note: e.Note, Undo: "no"}
	if e.MemoryID != "" {
		m, err := app.Memories.Get(ctx, e.MemoryID)
		if err != nil {
			return r, err
		}
		r.Title, r.Project = m.Title, names[m.ProjectID]
	}
	if e.After == "" {
		return r, nil
	}
	last, undone, err := app.Events.Last(ctx, e)
	if err != nil {
		return r, err
	}
	free, err := app.Memories.Undoable(ctx, last)
	switch {
	case undone:
		r.Undo = "done"
	case free:
		r.Undo = "yes"
	default:
		r.Undo = "later"
	}
	return r, err
}

func rowForKey(x secret.Secret) keyRow {
	if x.Agents == nil {
		x.Agents = []string{}
	}
	words := append(x.Kinds(), x.Projects...)
	for _, p := range x.Params {
		words = append(words, p.Name, p.Plain)
	}
	return keyRow{x.ID, x.Name, x.Agents, x.LastAt, x.LastNote, strings.Join(words, " "), x.Group()}
}

func fullKey(ctx context.Context, app *core.App, x secret.Secret) (keyFull, error) {
	k := keyFull{keyRow: rowForKey(x), Params: []keyParam{}, Uses: []keyUse{}}
	back := map[string]bool{}
	for _, name := range x.CanRevert {
		back[name] = true
	}
	for _, p := range x.Params {
		if p.Shared == nil {
			p.Shared = []string{}
		}
		k.Params = append(k.Params, keyParam{p.Name, p.Secret, p.Plain, p.Shared, back[p.Name]})
	}
	uses, err := app.Secrets.Trace(ctx, x.ID)
	for _, u := range uses {
		k.Uses = append(k.Uses, keyUse{u.At, u.Agent, u.Note, u.Project, append([]string{}, u.Params...), u.Times, u.Old, u.Agent == secret.Replaced})
	}
	return k, err
}

func agentRows(ctx context.Context, app *core.App) ([]agentRow, error) {
	all, err := app.Agents.List(ctx)
	out := []agentRow{}
	for _, s := range all {
		out = append(out, agentRow(agent.Status(s)))
	}
	return out, err
}
