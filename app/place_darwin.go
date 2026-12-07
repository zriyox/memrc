package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// bundledName is what the memrc command is called inside the app.
const bundledName = "memrc"

// reopenWith is only for tests.
var reopenWith []string

// restart opens the app again once this one is gone.
func (a *API) restart() error {
	wait := `p=$1; shift; while kill -0 "$p" 2>/dev/null; do sleep 0.1; done; open "$@"`
	c := exec.Command("/bin/sh", append([]string{"-c", wait, "sh", strconv.Itoa(os.Getpid()), whereWeAre()}, reopenWith...)...)
	if err := c.Start(); err != nil {
		return err
	}
	time.AfterFunc(300*time.Millisecond, a.quit)
	return nil
}

// whereWeAre is the path of the app we're in, empty if we aren't in one.
func whereWeAre() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	top := filepath.Dir(filepath.Dir(filepath.Dir(self)))
	if !strings.HasSuffix(top, ".app") {
		return ""
	}
	return top
}

// replaceable says whether the app can be. macOS runs a freshly downloaded one
// from a hidden copy, and that one can't.
func replaceable(app string) bool {
	return app != "" && !strings.Contains(app, "/AppTranslocation/") && writable(filepath.Dir(app))
}

func writable(dir string) bool {
	probe, err := os.MkdirTemp(dir, ".memrc-update-*")
	return err == nil && os.Remove(probe) == nil
}
