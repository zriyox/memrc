// Package inbox is a drop-off for notes from sandboxed agents. They can't reach
// the database, but most can write to /tmp.
package inbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const maxSize = 1 << 20

// ErrUnsafe means someone else could read or write the folder.
var ErrUnsafe = errors.New("the inbox folder isn't private")

// Put leaves one note.
func Put(dir string, note []byte) error {
	if len(note) > maxSize {
		return fmt.Errorf("that's too long to save from a sandbox (%d KB)", len(note)>>10)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := private(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, fmt.Sprintf("%020d-*.tmp", time.Now().UnixNano()))
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(note); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), f.Name()+".json")
}

// Each hands over every note, oldest first. A note is removed once take
// succeeds, and set aside if take says it's Bad.
func Each(dir string, take func(note []byte) error) error {
	if err := private(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	entries, err := os.ReadDir(dir) // sorted by name, which starts with the time
	if err != nil {
		return err
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if filepath.Ext(path) != ".json" {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
			continue
		}
		note, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		switch err := take(note); {
		case err == nil:
			os.Remove(path)
		case errors.Is(err, Bad):
			os.Rename(path, path+".bad")
		default:
			return err
		}
	}
	return nil
}

// Bad is what take returns for a note that will never work.
var Bad = errors.New("bad note")

// Own makes a folder nobody else can plant or read anything in, and refuses
// one that somebody else got to first.
func Own(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return private(dir)
}

// private makes sure nobody else can plant or read notes.
func private(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || !ours(info) {
		return ErrUnsafe
	}
	return nil
}
