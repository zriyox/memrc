// Command app is memrc's desktop window.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/zriyox/memrc/internal/home"
)

//go:embed all:frontend/dist
var dist embed.FS

// Tests built with the e2e tag hook in here. Otherwise these do nothing.
var (
	wrap    = func(h http.Handler) http.Handler { return h }
	started = func(*application.WebviewWindow, *API) {}
	browser []string // extra arguments for the one Windows shows us in
)

func main() {
	assets, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	api := &API{}
	app := application.New(application.Options{
		Name:        "memrc",
		Description: "One long-term memory for all your agents",
		Services:    []application.Service{application.NewService(api)},
		Assets:      application.AssetOptions{Handler: wrap(application.AssetFileServerFS(assets))},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows:     application.WindowsOptions{AdditionalBrowserArgs: browser},
	})
	api.clip = app.Clipboard
	api.browse = app.Browser.OpenURL
	api.quit = app.Quit
	api.freshen()
	go api.lookAround()
	api.emit = func(name string, data any) { app.Event.Emit(name, data) }
	go api.watchTeams()
	api.save = func(title, name string) (string, error) {
		return app.Dialog.SaveFile().SetMessage(title).SetFilename(name).PromptForSingleSelection()
	}
	api.pick = func(title string) (string, error) {
		return app.Dialog.OpenFile().SetMessage(title).CanChooseFiles(false).CanChooseDirectories(true).
			ShowHiddenFiles(true).SetDirectory(home.User()).PromptForSingleSelection()
	}
	if runtime.GOOS == "darwin" {
		app.Menu.SetApplicationMenu(menu())
	}

	at := api.loadPlace()
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "memrc", URL: "/", Width: at.W, Height: at.H, MinWidth: 860, MinHeight: 600,
		InitialPosition: at.position(), X: at.X, Y: at.Y,
		BackgroundColour: application.NewRGB(241, 241, 243),
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 40,
			// Without this, Tab skips every button.
			WebviewPreferences: application.MacWebviewPreferences{TabFocusesLinks: application.Enabled},
		},
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		w, h := window.Size()
		x, y := window.Position()
		api.savePlace(place{X: x, Y: y, W: w, H: h, Saved: true})
	})
	started(window, api)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// menu is there for the shortcuts in it: without an Edit menu, copy and paste
// don't work on a Mac.
func menu() *application.Menu {
	m := application.NewMenu()
	m.AddRole(application.AppMenu)
	m.AddRole(application.EditMenu)
	m.AddRole(application.WindowMenu)
	return m
}

// place is where the window was last time.
type place struct {
	X, Y, W, H int
	Saved      bool
}

func (p place) position() application.WindowStartPosition {
	if p.Saved {
		return application.WindowXY
	}
	return application.WindowCentered
}

func (a *API) loadPlace() place {
	p := place{W: 1092, H: 740}
	app, err := a.open()
	if err != nil {
		return p // the window will say what's wrong
	}
	raw, err := app.Setting(context.Background(), "window")
	if err != nil || json.Unmarshal([]byte(raw), &p) != nil || p.W < 860 || p.H < 600 {
		return place{W: 1092, H: 740}
	}
	return p
}

func (a *API) savePlace(p place) {
	app, err := a.open()
	if err != nil {
		return
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return
	}
	if err := app.SaveSetting(context.Background(), "window", string(raw)); err != nil {
		logProblem("window", err)
	}
}
