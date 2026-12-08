package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFindsRepositoriesOnlyInTheFolder(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "work")
	for _, d := range []string{"work/a/.git", "work/b/c/.git", "work/a/inside/.git", "work/.hidden/.git", "work/node_modules/x/.git", "outside/.git"} {
		os.MkdirAll(filepath.Join(top, d), 0o700)
	}
	os.MkdirAll(filepath.Join(dir, "worktree"), 0o700)
	os.WriteFile(filepath.Join(dir, "worktree", ".git"), []byte("gitdir: x"), 0o600)
	os.Symlink(filepath.Join(top, "outside"), filepath.Join(dir, "link"))
	var got []string
	findRepos(context.Background(), dir, func(root string) {
		rel, _ := filepath.Rel(dir, root)
		got = append(got, rel)
	})
	if !slices.Equal(got, []string{"a", filepath.Join("b", "c")}) {
		t.Errorf("%v", got)
	}
	ctx, stop := context.WithCancel(context.Background())
	n := 0
	findRepos(ctx, dir, func(string) { n++; stop() })
	if n != 1 {
		t.Errorf("it went on after being stopped: %d", n)
	}
}
