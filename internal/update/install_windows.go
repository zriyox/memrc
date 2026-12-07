package update

import (
	"context"
	"os/exec"
)

// Install starts the installer. It waits for the app to close, so that has to
// happen next, and opens the new one when it's done.
func Install(_ context.Context, setup, _ string) error {
	return exec.Command(setup, "/S", "/RESTART").Start()
}
