package main

import (
	"os"
	"path/filepath"
	"time"
)

// bundledName is what the memrc command is called next to the app.
const bundledName = "memrc-cli.exe"

// reopenWith is only for tests.
var reopenWith []string

// restart only closes the app. The installer is waiting for that, and opens the
// new one.
func (a *API) restart() error {
	time.AfterFunc(300*time.Millisecond, a.quit)
	return nil
}

// whereWeAre is the path of the app.
func whereWeAre() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	return self
}

// replaceable says whether the installer put us here. Elsewhere, updating would
// only make a second one.
func replaceable(app string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(app), "uninstall.exe"))
	return app != "" && err == nil
}
