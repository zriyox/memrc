package confedit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrChanged means the file isn't what it was when we looked.
var ErrChanged = errors.New("a settings file changed meanwhile, so nothing was written")

// Missing is the fingerprint of a file that doesn't exist.
const Missing = ""

// Fingerprint identifies a file's content.
func Fingerprint(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// Read returns a file and its fingerprint. A missing file is not an error.
func Read(path string) ([]byte, string, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Missing, nil
	}
	if err != nil {
		return nil, "", err
	}
	return content, Fingerprint(content), nil
}

// Write replaces a file in one step, as long as it's still what expect says. A
// link keeps pointing where it did, and the file keeps its permissions.
func Write(path string, content []byte, expect string) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if err := unchanged(path, expect); err != nil {
		return err
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
		// Renaming over a read-only file works, but whoever made it read-only
		// meant it.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return fmt.Errorf("%s can't be changed: %w", path, err)
		}
		f.Close()
	} else if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".memrc-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	if err := errors.Join(err, tmp.Chmod(mode), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := unchanged(path, expect); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Delete removes a file, as long as it's still what expect says.
func Delete(path, expect string) error {
	if err := unchanged(path, expect); err != nil {
		return err
	}
	return os.Remove(path)
}

func unchanged(path, expect string) error {
	_, now, err := Read(path)
	if err != nil {
		return err
	}
	if now != expect {
		return fmt.Errorf("%w: %s", ErrChanged, path)
	}
	return nil
}
