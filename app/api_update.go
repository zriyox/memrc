package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/internal/update"
)

// version is this build's, set by scripts/build-app.sh.
var version = unreleased

// What a build has that no release stamped.
const unreleased = "0.0.0"

// releases is where new versions come from. The private half of the key is in
// the repository's secrets, and nowhere near the code.
var releases = update.Source{
	API: "https://api.github.com/repos/zriyox/memrc/releases/latest",
	Key: decode("E7CvQHHTEhISgs7umwN4vzwtpny43xK3b2zkS3cDwdg="),
}

func decode(key string) []byte {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		panic(err)
	}
	return raw
}

// checkEvery is how often the app looks by itself. A version released in the
// afternoon should reach people the same day; an office of a dozen still stays
// far below what GitHub lets one address ask.
const checkEvery = time.Hour

// updateView is what there is to know about updating.
type updateView struct {
	Current string `json:"current"`
	Latest  string `json:"latest"` // empty if this is it
	Notes   string `json:"notes"`
	Auto    bool   `json:"auto"` // looks by itself
	Can     bool   `json:"can"`  // or the user has to do it by hand
}

// CheckUpdate looks for a new version. Unless asked to, only once an hour, and
// not at all if that's switched off, or if this was built here rather than
// released: nobody wants a build they're trying out replaced.
func (a *API) CheckUpdate(now bool) (updateView, error) {
	return with(a, func(ctx context.Context, app *core.App) (updateView, error) {
		v := updateView{Current: version, Can: replaceable(whereWeAre())}
		off, err := app.Setting(ctx, "update")
		if err != nil {
			return v, err
		}
		v.Auto = off != "off"
		last, err := app.Setting(ctx, "update_at")
		if err != nil {
			return v, err
		}
		at, _ := strconv.ParseInt(last, 10, 64)
		if !now && (!v.Auto || version == unreleased || a.found.Version == "" && time.Since(time.UnixMilli(at)) < checkEvery) {
			return v, nil
		}
		if a.found, err = releases.Latest(ctx); err != nil {
			return v, errOffline
		}
		if err := app.SaveSetting(ctx, "update_at", strconv.FormatInt(time.Now().UnixMilli(), 10)); err != nil {
			return v, err
		}
		if update.Newer(a.found.Version, version) {
			v.Latest, v.Notes = a.found.Version, a.found.Notes
		}
		return v, nil
	})
}

// InstallUpdate gets the version CheckUpdate found, and starts it. Progress
// comes as "update" events.
func (a *API) InstallUpdate() error {
	dir, err := os.MkdirTemp("", "memrc-*")
	if err != nil {
		return code(err)
	}
	if runtime.GOOS != "windows" { // there, the installer still needs it
		defer os.RemoveAll(dir)
	}
	last := time.Time{}
	pack, err := releases.Download(context.Background(), a.found, dir, func(done, all int64) {
		if time.Since(last) > 100*time.Millisecond {
			last = time.Now()
			a.emit("update", map[string]int64{"done": done, "all": all})
		}
	})
	if err != nil {
		return code(err)
	}
	if err := update.Install(context.Background(), pack, whereWeAre()); err != nil {
		return code(err)
	}
	return code(a.restart())
}

// OpenReleases is for those who have to update by hand.
func (a *API) OpenReleases() error { return code(a.browse(gitHub + "/releases/latest")) }

// freshen brings what's outside the app up to date with it: the command that
// hooks run, and what agents are told about memrc.
func (a *API) freshen() {
	app, err := a.open()
	if err != nil {
		return
	}
	a.freshenCommand(app)
	if err := app.Agents.Refresh(context.Background()); err != nil {
		logProblem("update", err)
	}
}

// freshenCommand replaces the command if this app brought another one. An old
// one couldn't read what a new one writes.
func (a *API) freshenCommand(app *core.App) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	have, err := os.ReadFile(app.Agents.Program())
	if err != nil {
		return // not set up yet
	}
	bundled := filepath.Join(filepath.Dir(self), bundledName)
	if ours, err := os.ReadFile(bundled); err != nil || bytes.Equal(ours, have) {
		return
	}
	if err := app.Install(bundled); err != nil {
		logProblem("update", err)
	}
}
