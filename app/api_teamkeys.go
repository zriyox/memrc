package main

import (
	"context"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/secret"
)

// teamKeyView is a key the team shares. There's no field for what it says.
type teamKeyView struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Who    string    `json:"who"`
	At     int64     `json:"at"`
	Locked bool      `json:"locked"`
	Print  string    `json:"print"` // what a colleague sees when we ask
	Envs   []envView `json:"envs"`
	Uses   []useView `json:"uses"`
}

type envView struct {
	Name   string     `json:"name"`
	Params []keyParam `json:"params"`
}

type useView struct {
	At    int64  `json:"at"`
	Who   string `json:"who"`
	Agent string `json:"agent"`
	What  string `json:"what"`
	Env   string `json:"env"`
	Note  string `json:"note"`
}

// TeamKey is one of a project's shared keys.
func (a *API) TeamKey(projectID, id string) (teamKeyView, error) {
	return with(a, func(ctx context.Context, app *core.App) (teamKeyView, error) {
		x, r, err := app.TeamKeys.Find(ctx, projectID, id)
		if err != nil {
			return teamKeyView{}, err
		}
		v := teamKeyView{x.ID, x.Name, x.Group, x.Who, x.At, x.Locked, "", []envView{}, []useView{}}
		if x.Locked {
			v.Print = app.TeamKeys.Print(ctx, r)
		}
		for _, e := range x.Envs {
			ev := envView{e.Name, []keyParam{}}
			for _, p := range e.Params {
				ev.Params = append(ev.Params, keyParam{Name: p.Name, Secret: p.Secret, Plain: p.Plain, Shared: []string{}})
			}
			v.Envs = append(v.Envs, ev)
		}
		uses, err := app.TeamKeys.Uses(ctx, r, x.ID)
		for _, u := range uses {
			v.Uses = append(v.Uses, useView{u.At, u.Who, u.Agent, u.What, u.Env, u.Note})
		}
		return v, err
	})
}

// SaveTeamKey gives a shared key what it needs for one environment.
func (a *API) SaveTeamKey(projectID, name, kind, env string, params []newParam) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		var parts []secret.Part
		for _, p := range params {
			parts = append(parts, secret.Part{Name: p.Name, Value: p.Value, Secret: p.Secret})
		}
		if err := app.TeamKeys.SaveParts(ctx, projectID, name, kind, env, parts, secret.By{}); err != nil {
			return err
		}
		return app.CatchUp(ctx, nil)
	})
}

// GiveKey shares one of the user's own keys.
func (a *API) GiveKey(id, projectID, name, env string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		x, err := app.Secrets.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := app.TeamKeys.Share(ctx, projectID, x.ID, name, x.Group(), env, secret.By{}); err != nil {
			return err
		}
		return app.CatchUp(ctx, nil)
	})
}

// PeekTeamKey returns a value, for someone who pressed the eye. Everyone gets to
// know.
func (a *API) PeekTeamKey(projectID, id, env, param string) (string, error) {
	return with(a, func(ctx context.Context, app *core.App) (value string, err error) {
		err = app.TeamKeys.Lend(ctx, projectID, id, env, param, secret.By{}, func(v []byte) error {
			value = string(v)
			return nil
		})
		if err == nil {
			err = app.CatchUp(ctx, nil)
		}
		return value, err
	})
}

// ReplaceTeamKey changes a value for everyone.
func (a *API) ReplaceTeamKey(projectID, id, env, param, value string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		if err := app.TeamKeys.Replace(ctx, projectID, id, env, param, []byte(value), secret.By{}); err != nil {
			return err
		}
		return app.CatchUp(ctx, nil)
	})
}

// RemoveTeamKey takes a shared key away from everyone.
func (a *API) RemoveTeamKey(projectID, id string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		return app.TeamKeys.Remove(ctx, projectID, id, secret.By{})
	})
}

// AllowMember lets a colleague use a project's keys.
func (a *API) AllowMember(projectID, member string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		r, err := app.Team.Of(ctx, projectID)
		if err != nil {
			return err
		}
		return app.TeamKeys.Approve(ctx, r, member)
	})
}

// ReadPaste works out what someone pasted.
func (a *API) ReadPaste(words string) pasteView {
	p, ok := secret.ReadPaste(words)
	v := pasteView{OK: ok, Kind: p.Group, Name: p.Name, Params: []newParam{}}
	for _, x := range p.Parts {
		v.Params = append(v.Params, newParam{x.Name, x.Secret, x.Value})
	}
	return v
}

type pasteView struct {
	OK     bool       `json:"ok"`
	Kind   string     `json:"kind"`
	Name   string     `json:"name"`
	Params []newParam `json:"params"`
}
