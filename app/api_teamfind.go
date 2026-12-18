package main

import (
	"context"
	"slices"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/search"
)

// teamHit is something the team shares, and why it was found.
type teamHit struct {
	Sort    string `json:"sort"` // doc, note or key
	Project string `json:"project"`
	ID      string `json:"id"`
	Kind    string `json:"kind"` // of a key: ssh, db or api
	Title   string `json:"title"`
	search.View
}

// FindInTeam looks through what the team shares.
func (a *API) FindInTeam(q string) ([]teamHit, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]teamHit, error) {
		// Searching only needs titles, not how pages compare with the code.
		all, err := listShelves(ctx, app, false)
		if err != nil {
			return nil, err
		}
		f, out := search.NewFinder(q), []teamHit{}
		docs, err := docParts(ctx, app)
		if err != nil {
			return out, err
		}
		notes, err := noteParts(ctx, app)
		if err != nil {
			return out, err
		}
		for _, s := range all {
			add := func(sort string, items []leaf, parts map[string][]search.Part) {
				for _, x := range items {
					if v, ok := f.View(x.Title, parts[x.ID]...); ok {
						out = append(out, teamHit{sort, s.Project, x.ID, x.Kind, x.Title, v})
					}
				}
			}
			add("doc", s.Docs, docs)
			add("note", s.Memories, notes)
			add("key", s.Keys, nil)
			add("doc", s.Maps, docs)
		}
		slices.SortStableFunc(out, func(a, b teamHit) int { return b.Rank() - a.Rank() })
		return out, nil
	})
}

func docParts(ctx context.Context, app *core.App) (map[string][]search.Part, error) {
	out := map[string][]search.Part{}
	repos, err := app.Team.Repos(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range repos {
		all, err := app.Team.Docs(ctx, r)
		if err != nil {
			return out, err
		}
		for _, d := range all {
			out[d.ID] = []search.Part{{Name: search.InBody, Text: d.Body}}
		}
	}
	return out, nil
}

func noteParts(ctx context.Context, app *core.App) (map[string][]search.Part, error) {
	out := map[string][]search.Part{}
	shared, err := app.Team.All(ctx)
	if err != nil {
		return out, err
	}
	all, err := app.Memories.List(ctx, memory.Filter{})
	for _, m := range all {
		if _, ok := shared[m.ID]; ok {
			out[m.ID] = []search.Part{{Name: search.InBody, Text: m.Body}, {Name: search.InSummary, Text: m.Summary}, {Name: search.InQuote, Text: m.Quote}}
		}
	}
	return out, err
}
