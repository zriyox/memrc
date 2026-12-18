// Package gitinfo asks git about a repository. Only teams need it: everything
// else works without git.
package gitinfo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/zriyox/memrc/internal/run"
)

var (
	// ErrNone means it's not a repository, or it has no commits, or there's no git.
	ErrNone = errors.New("there's no git history here")
	// ErrShallow means only part of the history is there.
	ErrShallow = errors.New("only part of the history is here; get the rest with: git fetch --unshallow")
)

func gitCmd(ctx context.Context, dir string, input []byte, args ...string) *exec.Cmd {
	// The app has no console of its own, and Windows would open one for git.
	c := run.Hidden(exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...))
	// Variables a hook of git's own might have set would point it elsewhere.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if input != nil {
		c.Stdin = bytes.NewReader(input)
	}
	return c
}

func git(ctx context.Context, dir string, input []byte, args ...string) (string, error) {
	out, err := gitCmd(ctx, dir, input, args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}

// FirstCommit is where a repository started. Everyone who has the code gets the
// same answer, whatever branch they're on.
func FirstCommit(ctx context.Context, dir string) (string, error) {
	if s, err := git(ctx, dir, nil, "rev-parse", "--is-shallow-repository"); err != nil {
		return "", ErrNone
	} else if strings.TrimSpace(s) == "true" {
		return "", ErrShallow
	}
	out, err := git(ctx, dir, nil, "rev-list", "--first-parent", "--max-parents=0", "HEAD")
	roots := strings.Fields(out)
	if err != nil || len(roots) == 0 {
		return "", ErrNone
	}
	return roots[len(roots)-1], nil
}

// Name is who git thinks the user is.
func Name(ctx context.Context, dir string) string {
	out, _ := git(ctx, dir, nil, "config", "user.name")
	return strings.TrimSpace(out)
}

// Branch is the name of the branch that's checked out, empty if it's none of
// them: a commit by itself, or no repository.
func Branch(ctx context.Context, dir string) string {
	out, err := git(ctx, dir, nil, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Head is the commit that's checked out, empty if there's none.
func Head(ctx context.Context, dir string) string {
	out, err := git(ctx, dir, nil, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Contains reports whether the code that's checked out includes a commit.
func Contains(ctx context.Context, dir, commit string) bool {
	_, err := git(ctx, dir, nil, "merge-base", "--is-ancestor", commit, "HEAD")
	return err == nil
}

// Top is the folder a checkout starts in, or dir if it isn't one.
func Top(ctx context.Context, dir string) string {
	out, err := git(ctx, dir, nil, "rev-parse", "--show-toplevel")
	if out = strings.TrimSpace(out); err != nil || out == "" {
		return dir
	}
	return out
}

// Tracked lists the files git knows here, or would if they were added.
func Tracked(ctx context.Context, dir string) ([]string, error) {
	out, err := git(ctx, dir, nil, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, ErrNone
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}

// Hashes says what files on disk are like right now. Ones that aren't there are
// left out.
func Hashes(ctx context.Context, dir string, files []string) (map[string]string, error) {
	var there []string
	for _, f := range files {
		if info, err := os.Stat(dir + "/" + f); err == nil && info.Mode().IsRegular() {
			there = append(there, f)
		}
	}
	if len(there) == 0 {
		return map[string]string{}, nil
	}
	out, err := git(ctx, dir, []byte(strings.Join(there, "\n")+"\n"), "hash-object", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	sums := strings.Fields(out)
	if len(sums) != len(there) {
		return nil, ErrNone
	}
	all := map[string]string{}
	for i, f := range there {
		all[f] = sums[i]
	}
	return all, nil
}

// Blobs is every version of a file in the commit that's checked out, by hash.
func Blobs(ctx context.Context, dir string) (map[string]bool, error) {
	out, err := git(ctx, dir, nil, "ls-tree", "-r", "HEAD")
	if err != nil {
		return nil, ErrNone
	}
	all := map[string]bool{}
	for lines := bufio.NewScanner(strings.NewReader(out)); lines.Scan(); {
		if f := strings.Fields(lines.Text()); len(f) > 2 {
			all[f[2]] = true
		}
	}
	return all, nil
}

// EverHadMany reports which of the blobs were anywhere in the history of
// what's checked out. One walk through the history answers for all of them.
func EverHadMany(ctx context.Context, dir string, blobs []string) map[string]bool {
	out := map[string]bool{}
	wanted := map[string]bool{}
	for _, b := range blobs {
		if b != "" {
			wanted[b] = false
			out[b] = false
		}
	}
	if len(wanted) == 0 {
		return out
	}
	walk, cancel := context.WithCancel(ctx)
	defer cancel()
	c := gitCmd(walk, dir, nil, "rev-list", "--objects", "HEAD")
	pipe, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		return out
	}
	left := len(wanted)
	lines := bufio.NewScanner(pipe)
	lines.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for lines.Scan() {
		hash, _, _ := strings.Cut(lines.Text(), " ")
		if _, ok := wanted[hash]; ok {
			delete(wanted, hash)
			out[hash] = true
			left--
			if left == 0 {
				cancel()
				break
			}
		}
	}
	_ = c.Wait()
	return out
}
