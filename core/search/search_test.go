package search

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/db"
)

var ctx = context.Background()

func setup(t *testing.T) (*Service, *memory.Service) {
	t.Helper()
	t.Setenv("MEMRC_INBOX", filepath.Join(t.TempDir(), "inbox"))
	d, err := db.Open(filepath.Join(t.TempDir(), "memrc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project (id, name, created_at) VALUES ('p1', 'one', 0), ('p2', 'two', 0)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	m := memory.New(d)
	return New(d, m), m
}

func save(t *testing.T, m *memory.Service, d memory.Draft) memory.Memory {
	t.Helper()
	r, err := m.Add(ctx, d, memory.AddMode{ForceNew: true})
	if err != nil {
		t.Fatal(err)
	}
	return r.Memory
}

func find(t *testing.T, s *Service, words, here string) string {
	t.Helper()
	hits, err := s.Find(ctx, words, here, 20)
	if err != nil {
		t.Fatalf("searching %q: %v", words, err)
	}
	var refs []string
	for _, h := range hits {
		refs = append(refs, h.Memory.Ref())
	}
	return strings.Join(refs, " ")
}

func TestFindsOtherFormsOfAWord(t *testing.T) {
	s, m := setup(t)
	want := save(t, m, memory.Draft{Global: true, Title: "Deployed from the release branch"})
	save(t, m, memory.Draft{Global: true, Title: "Invoices are built at night"})
	if got := find(t, s, "deploying releases", ""); got != want.Ref() {
		t.Errorf("found %q, want %q", got, want.Ref())
	}
}

func TestFillerWordsDontDecide(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{Global: true, Title: "What to do when you are not sure how it is done", Body: "What is it that you do, and how do you do it?"})
	want := save(t, m, memory.Draft{Global: true, Title: "Cat food", Body: "The shelter is on Mill Road."})
	if got := find(t, s, "where is the cat shelter", ""); got != want.Ref() {
		t.Errorf("found %q, want only %q", got, want.Ref())
	}
	if got := find(t, s, "what to do", ""); got == "" {
		t.Error("words that are all filler should still find something")
	}
}

func TestTitleBeatsBody(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{ProjectID: "p1", Title: "别的事", Body: "顺便提到测试库"})
	save(t, m, memory.Draft{ProjectID: "p1", Title: "测试库现用 my_app_db"})
	for words, want := range map[string]string{"测试库": "m2 m1", "my_app_db": "m2", "app": "m2", "没有的词": ""} {
		if got := find(t, s, words, "p1"); got != want {
			t.Errorf("%q found %q, want %q", words, got, want)
		}
	}
}

func TestOtherProjectsAreFoundButComeLater(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{ProjectID: "p2", Title: "deploy with make"})
	save(t, m, memory.Draft{Global: true, Title: "deploy with just"})
	save(t, m, memory.Draft{ProjectID: "p1", Title: "deploy with task"})
	save(t, m, memory.Draft{ProjectID: "p2", Title: "only here: zebra"})
	if got := find(t, s, "deploy", "p1"); got != "m3 m2 m1" {
		t.Errorf("order is %q", got)
	}
	if got := find(t, s, "zebra", "p1"); got != "m4" {
		t.Errorf("from another project: %q", got)
	}
}

func TestOddInputIsFine(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{ProjectID: "p1", Title: "库 something"})
	for _, words := range []string{
		"", " ", "库", `"`, `""`, "*", "-", "a*", `a" OR "b`, "NEAR(a b)", "title:x", "^a", "{a}", "😀", "\x00", strings.Repeat("很长的一段话 ", 5000),
	} {
		find(t, s, words, "p1")
	}
	if got := find(t, s, "库", ""); got != "m1" {
		t.Errorf("one character found %q", got)
	}
}

func TestIndexFollowsChanges(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{ProjectID: "p1", Title: "use pnpm"})
	check := func(when, words, want string) {
		t.Helper()
		if got := find(t, s, words, "p1"); got != want {
			t.Errorf("%s, %q found %q, want %q", when, words, got, want)
		}
	}
	r, _ := m.Add(ctx, memory.Draft{Title: "use yarn"}, memory.AddMode{Update: "m1"})
	check("after editing", "pnpm", "")
	check("after editing", "yarn", "m1")
	m.Archive(ctx, "m1", "you")
	check("after archiving", "yarn", "")
	m.Restore(ctx, "m1", "you")
	check("after restoring", "yarn", "m1")
	if _, err := m.Undo(ctx, r.EventID, "you"); err != nil {
		t.Fatal(err)
	}
	check("after undoing", "pnpm", "m1")
	check("after undoing", "yarn", "")
}

func TestReindexRepairsTheIndex(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{ProjectID: "p1", Title: "use pnpm"})
	s.db.Tx(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, `DELETE FROM memory_fts`); return err })
	if n, _ := m.Unindexed(ctx); n != 1 {
		t.Fatalf("missing %d", n)
	}
	if _, err := m.Reindex(ctx); err != nil {
		t.Fatal(err)
	}
	if got := find(t, s, "pnpm", "p1"); got != "m1" {
		t.Fatalf("found %q", got)
	}
}

func TestStartupStaysSmall(t *testing.T) {
	s, m := setup(t)
	for i := range 3000 {
		save(t, m, memory.Draft{ProjectID: "p1", Title: fmt.Sprintf("第 %d 条记忆，标题写得比较长一点点看看", i)})
		save(t, m, memory.Draft{Global: i%2 == 0, ProjectID: "p1", Title: fmt.Sprintf("global %d", i), Summary: strings.Repeat("长", 70)})
	}
	b, err := s.Startup(ctx, &project.Project{ID: "p1", Name: "one"}, "memrc", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(b.Text); b.Tokens > totalBudget || n > maxCharacters {
		t.Fatalf("%d tokens, %d characters", b.Tokens, n)
	}
	if b.Shown+b.Hidden != 6000 || !strings.Contains(b.Text, fmt.Sprintf("%d more.", b.Hidden)) {
		t.Fatalf("shown %d, hidden %d", b.Shown, b.Hidden)
	}
}

func TestPinnedAreAlwaysThere(t *testing.T) {
	s, m := setup(t)
	first := save(t, m, memory.Draft{Global: true, Title: "the pinned one"})
	if _, err := m.Pin(ctx, first.Ref(), true, "you"); err != nil {
		t.Fatal(err)
	}
	full := false
	for i := range 200 {
		x := save(t, m, memory.Draft{Global: true, Title: fmt.Sprintf("filler %d %s", i, strings.Repeat("长", 40))})
		if _, err := m.Pin(ctx, x.Ref(), true, "you"); err == memory.ErrPinFull {
			full = true
			m.Pin(ctx, x.Ref(), false, "you")
		}
	}
	if !full {
		t.Fatal("pinning never ran out of room")
	}
	b, err := s.Startup(ctx, nil, "memrc", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	all, _ := m.List(ctx, memory.Filter{Global: true})
	for _, x := range all {
		if x.Pinned && !strings.Contains(b.Text, x.Title) {
			t.Errorf("%s is pinned but missing", x.Ref())
		}
	}
	local := save(t, m, memory.Draft{ProjectID: "p1", Title: "local"})
	if _, err := m.Pin(ctx, local.Ref(), true, "you"); err != memory.ErrPinProject {
		t.Errorf("pinning a project memory gave %v", err)
	}
}

func TestFeedbackStaysInViewAheadOfNewerNotes(t *testing.T) {
	s, m := setup(t)
	rule := save(t, m, memory.Draft{ProjectID: "p1", Kind: "feedback", Title: "Never edit shipped migration files"})
	for i := range 600 {
		save(t, m, memory.Draft{ProjectID: "p1", Kind: "project", Title: fmt.Sprintf("Progress note %d %s", i, strings.Repeat("detail ", 6))})
	}
	b, err := s.Startup(ctx, &project.Project{ID: "p1", Name: "one"}, "memrc", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Hidden < 300 || !strings.Contains(b.Text, rule.Title) {
		t.Fatalf("shown %d, hidden %d; feedback rule missing from:\n%s", b.Shown, b.Hidden, b.Text)
	}
}
