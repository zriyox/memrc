package memory

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// claude is a pretend Claude folder.
type claude struct {
	t   *testing.T
	s   *Service
	dir string
}

func withClaude(t *testing.T) claude {
	t.Helper()
	top := t.TempDir()
	t.Setenv("HOME", top)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	return claude{t, setup(t), filepath.Join(top, ".claude", "projects", "-work-app", "memory")}
}

func (c claude) write(name, title, body string) {
	c.t.Helper()
	os.MkdirAll(c.dir, 0o755)
	text := fmt.Sprintf("---\nname: %s\ndescription: \"%s\"\nmetadata:\n  type: feedback\n---\n\n%s\n", name, title, body)
	path := filepath.Join(c.dir, name+".md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		c.t.Fatal(err)
	}
	// Tests rewrite files faster than some clocks tick.
	later := time.Now().Add(time.Duration(len(text)) * time.Second)
	os.Chtimes(path, later, later)
}

func (c claude) index(text string) {
	c.t.Helper()
	if err := os.WriteFile(filepath.Join(c.dir, "MEMORY.md"), []byte(text), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

func (c claude) pull() PullReport {
	c.t.Helper()
	r, err := c.s.Pull(ctx)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func (c claude) live() []Memory {
	c.t.Helper()
	all, err := c.s.List(ctx, Filter{})
	if err != nil {
		c.t.Fatal(err)
	}
	return all
}

func (c claude) takeOver() {
	c.t.Helper()
	err := c.s.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO agent (id, state) VALUES ('claude', 'on')`)
		return err
	})
	if err != nil {
		c.t.Fatal(err)
	}
}

func (c claude) many(n int) {
	for i := range n {
		c.write(fmt.Sprintf("f%d", i), fmt.Sprintf("title %d", i), "body")
	}
}

func TestPullReadsEverythingOnce(t *testing.T) {
	c := withClaude(t)
	c.many(5)
	c.index("- [Nice title](f0.md) — hook\n- [gone](nothing.md)\n")
	if r := c.pull(); r.Added != 5 {
		t.Fatalf("first pull: %+v", r)
	}
	if r := c.pull(); r.Added+r.Updated+r.Archived != 0 {
		t.Fatalf("second pull: %+v", r)
	}
	m := get(t, c.s, findTitle(t, c, "Nice title").Ref())
	if m.Summary != "title 0" || m.Body != "body" || m.Kind != "feedback" || m.Agent != "claude" || m.ProjectID == "" {
		t.Fatalf("got %+v", m)
	}
}

func findTitle(t *testing.T, c claude, title string) Memory {
	t.Helper()
	for _, m := range c.live() {
		if m.Title == title {
			return m
		}
	}
	t.Fatalf("no memory called %q", title)
	return Memory{}
}

func TestPullFollowsClaudesEdits(t *testing.T) {
	c := withClaude(t)
	c.many(5)
	c.pull()
	c.write("f0", "title 0", "a longer body")
	os.Remove(filepath.Join(c.dir, "f1.md"))
	c.write("f9", "title 9", "new")
	if r := c.pull(); r.Added != 1 || r.Updated != 1 || r.Archived != 1 {
		t.Fatalf("got %+v", r)
	}
	if got := findTitle(t, c, "title 0").Body; got != "a longer body" {
		t.Fatalf("body is %q", got)
	}
}

func TestChangingOnlyTheIndexChangesTheTitle(t *testing.T) {
	c := withClaude(t)
	c.many(1)
	c.pull()
	c.index("- [Renamed](f0.md)\n")
	c.pull()
	findTitle(t, c, "Renamed")
}

func TestLostFoldersArchiveNothing(t *testing.T) {
	c := withClaude(t)
	c.many(6)
	c.pull()

	os.Rename(c.dir, c.dir+"-away")
	if r := c.pull(); r.Archived != 0 || len(c.live()) != 6 {
		t.Fatalf("folder renamed: %+v, %d left", r, len(c.live()))
	}
	os.Rename(c.dir+"-away", c.dir)

	for i := range 4 {
		os.Remove(filepath.Join(c.dir, fmt.Sprintf("f%d.md", i)))
	}
	r := c.pull()
	if r.Archived != 0 || len(c.live()) != 6 || len(r.Vanished) != 1 {
		t.Fatalf("most files gone: %+v, %d left", r, len(c.live()))
	}
}

func TestClaudeIsInChargeUntilTakeover(t *testing.T) {
	c := withClaude(t)
	c.many(1)
	c.pull()
	if _, err := c.s.Add(ctx, Draft{Title: "mine"}, AddMode{Update: "m1"}); !errors.Is(err, ErrClaudeOwned) {
		t.Fatalf("before taking over: %v", err)
	}
	if _, err := c.s.Archive(ctx, "m1", "you"); err != nil {
		t.Fatalf("putting it away should be fine: %v", err)
	}
	if _, err := c.s.Restore(ctx, "m1", "you"); err != nil {
		t.Fatal(err)
	}

	c.takeOver()
	if _, err := c.s.Add(ctx, Draft{Title: "mine"}, AddMode{Update: "m1"}); err != nil {
		t.Fatalf("after taking over: %v", err)
	}
	c.write("f0", "title 0", "Claude changed it as well")
	c.pull()
	if got := get(t, c.s, "m1"); got.Title != "mine" || got.Body != "body" {
		t.Fatalf("our edit was lost: %+v", got)
	}
}

func TestAfterTakeoverNewFilesStillCount(t *testing.T) {
	c := withClaude(t)
	c.many(2)
	c.pull()
	c.takeOver()
	c.write("f5", "title 5", "from a session that was already open")
	c.write("f0", "title 0", "untouched here, so follow the file")
	os.Remove(filepath.Join(c.dir, "f1.md"))
	if r := c.pull(); r.Added != 1 || r.Updated != 1 || r.Archived != 0 {
		t.Fatalf("got %+v", r)
	}
}

func TestUndoingAnImport(t *testing.T) {
	c := withClaude(t)
	c.many(30)
	c.pull()
	c.takeOver()
	add(t, c.s, Draft{Title: "edited since", ProjectID: "x"}, AddMode{Update: "m1"})

	undone, err := c.s.Undo(ctx, 1, "you")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.live(); len(got) != 1 || got[0].Title != "edited since" {
		t.Fatalf("after undo: %d left", len(got))
	}
	if r := c.pull(); r.Added != 0 || len(c.live()) != 1 {
		t.Fatalf("the next pull brought them back: %+v", r)
	}
	if _, err := c.s.Undo(ctx, undone, "you"); err != nil {
		t.Fatal(err)
	}
	if got := len(c.live()); got != 30 {
		t.Fatalf("after bringing it back: %d", got)
	}
}

func TestUnreadableFileIsSkipped(t *testing.T) {
	c := withClaude(t)
	c.many(2)
	os.WriteFile(filepath.Join(c.dir, "bad.md"), []byte("no header here"), 0o644)
	if r := c.pull(); r.Added != 2 || len(r.Unreadable) != 1 {
		t.Fatalf("got %+v", r)
	}
}

func TestClaudeFolderIsRemembered(t *testing.T) {
	c := withClaude(t)
	real := filepath.Join(t.TempDir(), "elsewhere")
	c.dir = filepath.Join(real, "projects", "-work-app", "memory")
	c.many(2)
	t.Setenv("CLAUDE_CONFIG_DIR", real)
	c.pull()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	c.write("f7", "title 7", "added while the variable was not set")
	if r := c.pull(); r.Added != 1 {
		t.Fatalf("got %+v", r)
	}
}

func TestRepeatedFileIsReadOnce(t *testing.T) {
	c := withClaude(t)
	c.many(1)
	c.index("- [Same](f0.md)\n- [Same](z.md)\n")
	c.write("z", "title 0", "body")
	if r := c.pull(); r.Added != 1 || len(r.Repeats) != 1 {
		t.Fatalf("got %+v", r)
	}
	if r := c.pull(); len(r.Repeats) != 0 {
		t.Fatalf("looked at it again: %+v", r)
	}
	c.write("z", "title 0", "now something of its own")
	if r := c.pull(); r.Added != 1 {
		t.Fatalf("got %+v", r)
	}
}
