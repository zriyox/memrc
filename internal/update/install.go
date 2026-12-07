//go:build !windows

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Install puts the app on a disk image where the old one is.
func Install(ctx context.Context, image, app string) error {
	// Next to the app, because moving it has to work in one step.
	dir, err := os.MkdirTemp(filepath.Dir(app), ".memrc-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	disk, fresh, old := filepath.Join(dir, "disk"), filepath.Join(dir, "memrc.app"), filepath.Join(dir, "old.app")
	if err := os.Mkdir(disk, 0o700); err != nil {
		return err
	}
	if err := tool(ctx, "/usr/bin/hdiutil", "attach", "-quiet", "-nobrowse", "-readonly", "-mountpoint", disk, image); err != nil {
		return err
	}
	err = tool(ctx, "/usr/bin/ditto", filepath.Join(disk, "memrc.app"), fresh)
	if err := errors.Join(err, tool(context.WithoutCancel(ctx), "/usr/bin/hdiutil", "detach", "-quiet", "-force", disk)); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(fresh, "Contents", "Info.plist")); err != nil {
		return err
	}
	if err := os.Rename(app, old); err != nil {
		return err
	}
	if err := os.Rename(fresh, app); err != nil {
		return errors.Join(err, os.Rename(old, app))
	}
	return nil
}

func tool(ctx context.Context, name string, args ...string) error {
	if out, err := exec.CommandContext(ctx, name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(name), err, out)
	}
	return nil
}
