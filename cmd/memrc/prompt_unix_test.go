//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestAFolderOthersCanWriteIsNotBelieved(t *testing.T) {
	b := newBox(t)
	for i := range 25 {
		b.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i))
	}
	b.ok("add", "--new", "--title", "发布通知值班群 chat_id")
	dir := filepath.Join(b.home, "inbox-told")
	if err := os.Mkdir(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o777) // someone else got there first
	// Nothing in it can be trusted, and nothing can be kept in it, so it says nothing.
	for range 2 {
		if got := b.told("s", "发到发布通知值班群去"); got != "" {
			t.Fatalf("%q", got)
		}
	}
	if all, _ := os.ReadDir(dir); len(all) != 0 {
		t.Fatalf("it wrote there: %v", all)
	}
}
