package main

import (
	"strings"
	"testing"
)

func TestUnlinkingAClaudeThatNeverRememberedAnything(t *testing.T) {
	b := newBox(t)
	b.file(".claude/settings.json", "{}\n")
	b.file(".claude/projects/.keep", "")
	before := b.snapshot()
	b.ok("setup")
	b.ok("link", "claude", "--yes")
	b.ok("add", "--new", "--title", "saved after linking")
	out, code := b.run("unlink", "claude", "--yes")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	after := b.snapshot()
	if after[".claude/settings.json"] != before[".claude/settings.json"] {
		t.Fatalf("settings: %q", after[".claude/settings.json"])
	}
	found := false
	for path, body := range after {
		if strings.HasPrefix(path, ".claude/projects/") && strings.Contains(body, "saved after linking") {
			found = true
		}
	}
	if !found {
		t.Fatal("Claude didn't get the memory back")
	}
}
