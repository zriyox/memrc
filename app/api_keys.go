package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/secret"
	"github.com/zriyox/memrc/internal/chats"
	"github.com/zriyox/memrc/internal/home"
)

// Values go in. The only ways out are CopyKey and RevealKey, and both need the
// user to ask for one value at a time.

// clipLife is how long a copied key stays on the clipboard.
const clipLife = 30 * time.Second

// clipboard is the system's.
type clipboard interface {
	SetText(text string) bool
	Text() (string, bool)
}

// Keys lists every key.
func (a *API) Keys() ([]keyRow, error) {
	return with(a, func(ctx context.Context, app *core.App) ([]keyRow, error) {
		all, err := app.Secrets.List(ctx)
		out := []keyRow{}
		for _, x := range all {
			out = append(out, rowForKey(x))
		}
		return out, err
	})
}

// Key returns one key and what it was used for.
func (a *API) Key(id string) (keyFull, error) {
	return with(a, func(ctx context.Context, app *core.App) (keyFull, error) {
		x, err := app.Secrets.Get(ctx, id)
		if err != nil {
			return keyFull{}, err
		}
		return fullKey(ctx, app, x)
	})
}

// newParam is a parameter someone typed in.
type newParam struct {
	Name   string `json:"name"`
	Secret bool   `json:"secret"`
	Value  string `json:"value"`
}

// AddKey saves a key and returns its ID.
func (a *API) AddKey(name string, params []newParam, note string) (string, error) {
	return with(a, func(ctx context.Context, app *core.App) (string, error) {
		if _, err := app.Secrets.Get(ctx, name); err == nil {
			return "", secret.ErrTaken
		}
		x, err := app.Secrets.Save(ctx, name, typedIn(params), secret.By{Note: note})
		return x.ID, err
	})
}

// AddParams gives a key more parameters.
func (a *API) AddParams(id string, params []newParam, note string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		x, err := app.Secrets.Get(ctx, id)
		if err != nil {
			return err
		}
		for _, p := range params {
			if slices.ContainsFunc(x.Params, func(q secret.Param) bool { return q.Name == p.Name }) {
				return secret.ErrTaken
			}
		}
		_, err = app.Secrets.Save(ctx, x.Name, typedIn(params), secret.By{Note: note})
		return err
	})
}

func typedIn(params []newParam) []secret.Input {
	var out []secret.Input
	for _, p := range params {
		in := secret.Input{Name: p.Name}
		if p.Secret {
			in.Value = []byte(p.Value)
		} else {
			in.Plain = p.Value
		}
		out = append(out, in)
	}
	return out
}

// replacePlan is what replacing a key would touch.
type replacePlan struct {
	Files  []filePlace `json:"files"`
	Shared []string    `json:"shared"`
}

type filePlace struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// PlanReplace finds the files that still have a parameter's value in them.
func (a *API) PlanReplace(id, param string) (replacePlan, error) {
	return with(a, func(ctx context.Context, app *core.App) (replacePlan, error) {
		p := replacePlan{Files: []filePlace{}, Shared: []string{}}
		x, err := app.Secrets.Get(ctx, id)
		if err != nil {
			return p, err
		}
		for _, q := range x.Params {
			if q.Name == param && q.Shared != nil {
				p.Shared = q.Shared
			}
		}
		places, err := app.Secrets.FindOld(ctx, id, param)
		for _, f := range places {
			p.Files = append(p.Files, filePlace{f.Path, f.Line})
		}
		return p, err
	})
}

// replaceReport is how it went.
type replaceReport struct {
	Changed int      `json:"changed"`
	Skipped []string `json:"skipped"`
}

func report(r secret.Report) replaceReport {
	out := replaceReport{Changed: len(r.Changed), Skipped: []string{}}
	for _, f := range r.Skipped {
		out.Skipped = append(out.Skipped, f.Path)
	}
	return out
}

// ReplaceKey gives a parameter a new value.
func (a *API) ReplaceKey(id, param, value string, files []string, together bool) (replaceReport, error) {
	return with(a, func(ctx context.Context, app *core.App) (replaceReport, error) {
		r, err := app.Secrets.Replace(ctx, secret.Replacement{
			Ref: id, Param: param, Value: []byte(value), Files: files, Together: together, Alone: !together,
		}, "you")
		return report(r), err
	})
}

// RevertKey brings back a parameter's previous value.
func (a *API) RevertKey(id, param string) (replaceReport, error) {
	return with(a, func(ctx context.Context, app *core.App) (replaceReport, error) {
		r, err := app.Secrets.Revert(ctx, id, param, "you")
		return report(r), err
	})
}

// RenameKey gives a key another name.
func (a *API) RenameKey(id, name string) error {
	return do(a, func(ctx context.Context, app *core.App) error { return app.Secrets.Rename(ctx, id, name) })
}

// DeleteKey removes a key for good.
func (a *API) DeleteKey(id string) error {
	return do(a, func(ctx context.Context, app *core.App) error { return app.Secrets.Delete(ctx, id, "you") })
}

// CopyKey puts a value on the clipboard for half a minute.
func (a *API) CopyKey(id, param string) error {
	return do(a, func(ctx context.Context, app *core.App) error {
		return app.Secrets.Lend(ctx, id, param, func(value []byte) error {
			if !a.clip.SetText(string(value)) {
				return errClipboard
			}
			salt := make([]byte, 32)
			rand.Read(salt)
			mark := mac(salt, value)
			time.AfterFunc(clipLife, func() {
				// Whatever else was copied since isn't ours to clear.
				if now, ok := a.clip.Text(); ok && hmac.Equal(mac(salt, []byte(now)), mark) {
					a.clip.SetText("")
				}
			})
			return nil
		})
	})
}

// RevealKey returns a value, for someone who pressed the eye next to it.
func (a *API) RevealKey(id, param string) (string, error) {
	return with(a, func(ctx context.Context, app *core.App) (value string, err error) {
		err = app.Secrets.Lend(ctx, id, param, func(v []byte) error {
			value = string(v)
			return nil
		})
		return value, err
	})
}

func mac(key, value []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(value)
	return h.Sum(nil)
}

// scanProgress is sent to the window while old conversations are searched.
type scanProgress struct {
	Done   int    `json:"done"`
	All    int    `json:"all"`
	Ended  bool   `json:"ended"`
	Found  int    `json:"found"`
	Named  int    `json:"named"`
	Broken int    `json:"broken"`
	Error  string `json:"error"`
}

// ScanChats starts looking for keys in old conversations. It returns right
// away; progress comes as "scan" events. unnamed is what to call the ones found.
func (a *API) ScanChats(unnamed string) error {
	return do(a, func(_ context.Context, app *core.App) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.stop != nil {
			return nil // already at it
		}
		ctx, stop := context.WithCancel(context.Background())
		a.stop = stop
		go a.scan(ctx, app, unnamed)
		return nil
	})
}

func (a *API) scan(ctx context.Context, app *core.App, unnamed string) {
	end := scanProgress{Ended: true}
	dirs, err := app.Memories.ClaudeDirs(ctx)
	if err == nil {
		var r secret.ScanResult
		last := time.Time{}
		r, err = app.Secrets.Scan(ctx, chats.List(dirs, home.Codex()), secret.ScanOptions{
			Unnamed: unnamed,
			Project: func(dir string) string { return app.Projects.NameOf(ctx, dir) },
			Progress: func(done, all int) {
				if time.Since(last) > 100*time.Millisecond {
					last = time.Now()
					a.emit("scan", scanProgress{Done: done, All: all})
				}
			},
		})
		end.Found, end.Named, end.Broken = r.Found, r.Named, r.Broken
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		end.Error = code(err).Error()
	}
	a.mu.Lock()
	a.stop()
	a.stop = nil
	a.mu.Unlock()
	a.emit("scan", end)
}

// StopScan stops it. Starting again carries on from there.
func (a *API) StopScan() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop != nil {
		a.stop()
	}
}

// ExportRecovery asks where to put the recovery code and saves it there. It
// returns false if the user changed their mind.
func (a *API) ExportRecovery(title, name string) (bool, error) {
	return with(a, func(ctx context.Context, app *core.App) (bool, error) {
		text, err := app.Secrets.RecoveryCode(ctx)
		if err != nil {
			return false, err
		}
		path, err := a.save(title, name)
		if err != nil || path == "" {
			return false, err
		}
		if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
			return false, err
		}
		return true, app.SaveSetting(ctx, "recovery", "done")
	})
}
