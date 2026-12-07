package core

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/zriyox/memrc/internal/home"
)

// Install copies a memrc program to where hooks expect it.
func (a *App) Install(self string) error {
	target := a.Agents.Program()
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	if self == target {
		return nil
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(target), ".memrc-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Chmod(0o755), out.Close()); err != nil {
		return err
	}
	if os.Rename(out.Name(), target) == nil {
		return nil
	}
	// Windows won't replace a program that's running, but it can be moved away.
	old := target + ".old"
	os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		return err
	}
	return os.Rename(out.Name(), target)
}

// PutOnPath lets people type plain "memrc". It returns advice if it couldn't.
func (a *App) PutOnPath() string {
	program := a.Agents.Program()
	bin := filepath.Join(home.User(), ".local", "bin")
	link := filepath.Join(bin, "memrc")
	advice := fmt.Sprintf("To type plain \"memrc\", add this folder to your PATH: %s", filepath.Dir(program))
	if !slices.Contains(filepath.SplitList(os.Getenv("PATH")), bin) {
		return advice
	}
	if to, err := os.Readlink(link); err == nil && to == program {
		return ""
	}
	if _, err := os.Lstat(link); err == nil {
		return fmt.Sprintf("%s already exists and isn't ours, so it was left alone. %s", link, advice)
	}
	if err := os.Symlink(program, link); err != nil {
		return advice
	}
	return ""
}
