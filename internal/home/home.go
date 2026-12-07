// Package home says where memrc keeps its files.
package home

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// User is the home directory of whoever is running memrc, or empty if there's
// no way to tell.
func User() string {
	dir, err := os.UserHomeDir()
	if set := os.Getenv("HOME"); set != "" && testing.Testing() {
		dir, err = set, nil // Windows has another name for it
	}
	if err != nil {
		dir = accountHome()
	}
	if dir != "" {
		dir = filepath.Clean(dir)
	}
	forbid(dir, func(real string) bool { return dir == real })
	return dir
}

// Dir is where memrc keeps its data: $MEMRC_HOME, or ~/.memrc.
func Dir() string {
	if dir := os.Getenv("MEMRC_HOME"); dir != "" {
		forbid(dir, func(real string) bool { return inside(dir, filepath.Join(real, ".memrc")) })
		return dir
	}
	return filepath.Join(User(), ".memrc")
}

// Claude is where Claude Code says it keeps its files, if it's running us.
func Claude() string {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir != "" {
		forbid(dir, func(real string) bool { return inside(dir, real) })
	}
	return dir
}

// Codex is where Codex keeps its files: $CODEX_HOME, or ~/.codex.
func Codex() string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		forbid(dir, func(real string) bool { return inside(dir, real) })
		return dir
	}
	return filepath.Join(User(), ".codex")
}

// KeyFile unlocks people's keys. It's kept away from the database on purpose, so
// that losing one isn't losing both.
func KeyFile() string { return filepath.Join(User(), ".config", "memrc", "key") }

// Inbox holds notes saved from inside a sandbox until a later run can store
// them. It lives in /tmp because sandboxes usually allow writing there.
func Inbox() string {
	if dir := os.Getenv("MEMRC_INBOX"); dir != "" {
		return dir
	}
	if testing.Testing() {
		panic("test is using the real inbox; set MEMRC_INBOX with t.Setenv first")
	}
	if os.Getuid() < 0 { // Windows, where the temporary folder is already private
		return filepath.Join(os.TempDir(), "memrc-inbox")
	}
	return filepath.Join("/tmp", fmt.Sprintf("memrc-%d", os.Getuid()))
}

// forbid stops a test that is about to work on someone's real data. Getting
// this wrong could rewrite their memories, so it panics rather than returning
// an error, and it refuses when it can't tell.
func forbid(dir string, bad func(real string) bool) {
	if !testing.Testing() {
		return
	}
	if real := accountHome(); real == "" || bad(real) {
		panic("test is using real data in " + dir + "; point HOME, MEMRC_HOME and CLAUDE_CONFIG_DIR elsewhere with t.Setenv")
	}
}

func inside(dir, top string) bool {
	rel, err := filepath.Rel(top, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// accountHome is the home directory on record, whatever $HOME says.
func accountHome() string {
	u, err := user.LookupId(strconv.Itoa(os.Getuid()))
	if err != nil {
		if u, err = user.Current(); err != nil {
			return ""
		}
	}
	return filepath.Clean(u.HomeDir)
}
