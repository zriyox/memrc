package main

import (
	"slices"
	"strings"
	"testing"
)

func TestLongBodyFromStandardInput(t *testing.T) {
	box := newBox(t)
	title := strings.Repeat("砾舟", 40)
	body := strings.Repeat("砾舟\n\"$\"🪨旧库。", 300)
	command := box.cmd("add", "--title", title, "--body", "-")
	command.Stdin = strings.NewReader(body + "\n")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	rows := box.list()
	if len(rows) != 1 || rows[0].Title != title || rows[0].Body != body {
		t.Fatal("the title or standard input did not round-trip at the Unicode limit")
	}
}

func TestRejectOversizedAddAndUpdate(t *testing.T) {
	box := newBox(t)
	box.ok("add", "--title", "Original", "--body", "Keep this")
	before := box.list()
	if len(before) != 1 {
		t.Fatal("missing original")
	}
	for _, args := range [][]string{
		{"--title", strings.Repeat("界", 81)},
		{"--title", "Other", "--body", strings.Repeat("🪨", 3001), "--new"},
		{"--title", "Changed", "--body", strings.Repeat("界", 3001), "--update", before[0].ID},
	} {
		output, code := box.run(append([]string{"add"}, args...)...)
		if code != 1 || !strings.Contains(output, "81") && !strings.Contains(output, "3001") {
			t.Fatalf("missing length error: exit %d, %q", code, output)
		}
		if !slices.Equal(box.list(), before) {
			t.Fatal("a rejected command changed stored data")
		}
	}
}
