package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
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

func TestCorrectDecisionInMatchingProject(t *testing.T) {
	box := newBox(t)
	box.ok("add", "--title", "Order database", "--body", "Keep SQLite")
	original := box.list()[0]
	box.file("other/.git/config", "[remote \"origin\"]\n\turl = git@host:me/other.git\n")
	box.dir = filepath.Join(box.home, "other")
	box.ok("add", "--title", original.Title, "--body", "Use Postgres", "--summary", "OrchidJSONB")
	var hits []view
	if err := json.Unmarshal([]byte(box.ok("recall", "OrchidJSONB", "--json")), &hits); err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Project != "other" || hits[0].ID == original.ID {
		t.Fatalf("summary did not resolve the right project: %+v", hits)
	}
	ref := hits[0].ID
	if _, code := box.run("add", "--update", ref, "--body", "Missing title"); code == 0 {
		t.Fatal("accepted an update without a title")
	}
	box.ok("add", "--update", ref, "--title", "New orders only", "--body", "Do not migrate legacy orders")
	rows := box.list()
	if len(rows) != 2 || !slices.Contains(rows, original) {
		t.Fatal("the unrelated project changed")
	}
	for _, row := range rows {
		if row.ID == ref && row.Project == "other" && row.Title == "New orders only" &&
			row.Body == "Do not migrate legacy orders" && row.Summary == "OrchidJSONB" {
			return
		}
	}
	t.Fatal("the correction did not preserve the target ID, scope and summary")
}

func TestSimilarMemoriesDoNotPreselectAnUpdateAcrossScopes(t *testing.T) {
	box := newBox(t)
	box.ok("add", "--global", "--title", "Use pnpm for builds")
	for _, count := range []int{1, 2} {
		if count == 2 {
			box.ok("add", "--new", "--title", "Use pnpm for local builds")
		}
		before := box.list()
		output, code := box.run("add", "--title", "Use pnpm for all builds")
		if code != 3 || len(before) != count || !slices.Equal(box.list(), before) {
			t.Fatalf("expected an unresolved choice with no writes, got exit %d", code)
		}
		for _, row := range before {
			if !strings.Contains(output, row.where()) || strings.Count(output, row.ID) != 1 {
				t.Errorf("missing scope or preselected candidate %s: %q", row.ID, output)
			}
		}
	}
}

func TestBurstSessionOverflowMovesToOnDemandWithWarning(t *testing.T) {
	box := newBox(t)
	saveAs := func(args ...string) string {
		c := box.cmd(append([]string{"add"}, args...)...)
		c.Env = append(c.Env, "CODEX_THREAD_ID=goal-burst")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("add %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	for i := 1; i <= 5; i++ {
		out := saveAs("--new", "--title", fmt.Sprintf("Distinct subsystem note %d", i))
		if out != fmt.Sprintf("saved m%d\n", i) {
			t.Fatalf("save %d: %q", i, out)
		}
	}
	sixth := saveAs("--new", "--title", "Benchmark run 6 for orchidparser")
	if !strings.Contains(sixth, "saved m6 (on-demand only: 6 saved in this session") {
		t.Fatalf("sixth output: %q", sixth)
	}
	// Feedback rules always remain live at startup even in a long session.
	seventh := saveAs("--new", "--kind", "feedback", "--title", "Never edit shipped migrations")
	if seventh != "saved m7\n" {
		t.Fatalf("feedback output: %q", seventh)
	}

	input := `{"cwd":"` + box.dir + `","session_id":"fresh"}`
	startup, code, _ := box.hook(input, "session-start", "--agent", "codex")
	if code != 0 || strings.Contains(startup, "orchidparser") || !strings.Contains(startup, "Never edit shipped migrations") {
		t.Fatalf("startup text: %s", startup)
	}
	// On-demand notes remain searchable.
	if found := box.ok("recall", "orchidparser"); !strings.Contains(found, "m6") {
		t.Fatalf("recall missed on-demand note: %s", found)
	}
}
