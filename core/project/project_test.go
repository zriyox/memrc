package project

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/zriyox/memrc/internal/db"
)

var ctx = context.Background()

// setup gives a service with an empty database and a temporary home to build
// folders in.
func setup(t *testing.T) (*Service, string) {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", top)
	d, err := db.Open(filepath.Join(t.TempDir(), "memrc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return New(d), top
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo makes a git repository with the given remotes, as name, url pairs.
func repo(t *testing.T, dir string, remotes ...string) string {
	t.Helper()
	config := "[core]\n\tbare = false\n"
	for i := 0; i < len(remotes); i += 2 {
		config += "[remote \"" + remotes[i] + "\"]\n\turl = " + remotes[i+1] + "\n\tfetch = x\n"
	}
	write(t, filepath.Join(dir, ".git", "config"), config)
	return dir
}

func resolve(t *testing.T, s *Service, dir string) *Project {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := s.Resolve(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWorktreesAndSubfoldersAreOneProject(t *testing.T) {
	s, top := setup(t)
	main := repo(t, filepath.Join(top, "app"), "origin", "git@github.com:me/app.git")
	tree := filepath.Join(top, "elsewhere", "app-fix")
	private := filepath.Join(main, ".git", "worktrees", "app-fix")
	write(t, filepath.Join(tree, ".git"), "gitdir: "+private+"\n")
	write(t, filepath.Join(private, "commondir"), "../..\n")

	want := resolve(t, s, main)
	for _, dir := range []string{filepath.Join(main, "a", "b"), tree, filepath.Join(tree, "a")} {
		if got := resolve(t, s, dir); got.ID != want.ID || got.Root != main {
			t.Errorf("%s is %+v, want %+v", dir, got, want)
		}
	}
}

func TestTwoClonesAreOneProject(t *testing.T) {
	s, top := setup(t)
	a := resolve(t, s, repo(t, filepath.Join(top, "a"), "origin", "git@github.com:me/app.git"))
	b := resolve(t, s, repo(t, filepath.Join(top, "b"), "origin", "https://user:token@GitHub.com/me/app"))
	if a.ID != b.ID {
		t.Fatal("two clones of one repository became two projects")
	}
}

func TestOnlyRemoteCountsWithoutOrigin(t *testing.T) {
	s, top := setup(t)
	a := resolve(t, s, repo(t, filepath.Join(top, "a"), "work", "git@host:me/app.git"))
	b := resolve(t, s, repo(t, filepath.Join(top, "b"), "other", "git@host:me/app.git"))
	if a.ID != b.ID {
		t.Fatal("a single remote should identify the project")
	}
}

func TestSeveralRemotesWithoutOriginGoByPath(t *testing.T) {
	s, top := setup(t)
	a := resolve(t, s, repo(t, filepath.Join(top, "a"), "x", "git@host:me/app.git", "y", "git@host:you/app.git"))
	b := resolve(t, s, repo(t, filepath.Join(top, "b"), "x", "git@host:me/app.git", "y", "git@host:you/app.git"))
	if a.ID == b.ID {
		t.Fatal("ambiguous remotes should not join two folders")
	}
	if again := resolve(t, s, filepath.Join(top, "a")); again.ID != a.ID {
		t.Fatal("the same folder changed project")
	}
}

func TestMovedFolderIsStillTheSameProject(t *testing.T) {
	s, top := setup(t)
	before := resolve(t, s, repo(t, filepath.Join(top, "old"), "origin", "git@host:me/app.git"))
	if err := os.Rename(filepath.Join(top, "old"), filepath.Join(top, "new")); err != nil {
		t.Fatal(err)
	}
	if after := resolve(t, s, filepath.Join(top, "new")); after.ID != before.ID {
		t.Fatal("moving the folder lost the project")
	}
}

func TestPlainFolderIsItsOwnProject(t *testing.T) {
	s, top := setup(t)
	a, b := resolve(t, s, filepath.Join(top, "notes")), resolve(t, s, filepath.Join(top, "notes", "sub"))
	if a == nil || b == nil || a.ID == b.ID {
		t.Fatalf("got %+v and %+v", a, b)
	}
}

func TestHomeAndAboveAreNotProjects(t *testing.T) {
	s, top := setup(t)
	repo(t, top, "origin", "git@host:me/dotfiles.git")
	for _, dir := range []string{top, filepath.Dir(top), "/"} {
		p, err := s.Resolve(ctx, dir)
		if err != nil || p != nil {
			t.Errorf("%s gave %+v, %v", dir, p, err)
		}
	}
	if p := resolve(t, s, filepath.Join(top, "work")); p == nil || p.Root != filepath.Join(top, "work") {
		t.Errorf("a folder under a dotfiles home gave %+v", p)
	}
}

func TestOldClaudeFolderJoinsItsProjectLater(t *testing.T) {
	s, top := setup(t)
	dir := filepath.Join(top, "我的 app")
	var old Project
	err := s.db.Tx(ctx, func(tx *sql.Tx) (err error) {
		old, err = ForClaude(ctx, tx, ClaudeFolder(dir), nil)
		return err
	})
	if err != nil || old.Root != "" {
		t.Fatalf("placeholder %+v, %v", old, err)
	}
	if p := resolve(t, s, repo(t, dir)); p.ID != old.ID || p.Root != dir || p.Name != "我的 app" {
		t.Fatalf("got %+v, want it to take over %+v", p, old)
	}
}

func TestPlaceholderIsMergedIntoAKnownProject(t *testing.T) {
	s, top := setup(t)
	known := resolve(t, s, repo(t, filepath.Join(top, "a"), "origin", "git@host:me/app.git"))
	moved := filepath.Join(top, "b")
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := ForClaude(ctx, tx, ClaudeFolder(moved), nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := resolve(t, s, repo(t, moved, "origin", "git@host:me/app.git")); p.ID != known.ID {
		t.Fatalf("got %+v, want %+v", p, known)
	}
	if all, _ := s.List(ctx); len(all) != 1 {
		t.Fatalf("the placeholder is still there: %+v", all)
	}
}

func TestClaudeFolderOfAWorktreeBelongsToTheRepository(t *testing.T) {
	s, top := setup(t)
	main := repo(t, filepath.Join(top, "app"))
	tree := filepath.Join(top, "app-fix")
	private := filepath.Join(main, ".git", "worktrees", "app-fix")
	write(t, filepath.Join(tree, ".git"), "gitdir: "+private+"\n")
	write(t, filepath.Join(private, "commondir"), "../..\n")
	want := resolve(t, s, main)
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		got, err := ForClaude(ctx, tx, ClaudeFolder(tree), []string{top, tree})
		if got.ID != want.ID {
			t.Errorf("got %+v, want %+v", got, want)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestShortName(t *testing.T) {
	for in, want := range map[string]string{
		"-Users-me-Desktop-work-shop":                           "Users-me-Desktop-work-shop",
		"-Volumes-disk-work------07---shop":                     "shop",
		"-a-very-long-path-that-keeps-going-until-the-web-shop": "keeps-going-until-the-web-shop",
		"----": "----",
	} {
		if got := shortName(in); got != want {
			t.Errorf("shortName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFoldersClaudeCantTellApartStayApart(t *testing.T) {
	s, top := setup(t)
	a, b := filepath.Join(top, "商城"), filepath.Join(top, "后台")
	if ClaudeFolder(a) != ClaudeFolder(b) {
		t.Fatal("this test needs two names Claude can't tell apart")
	}
	first, second := resolve(t, s, repo(t, a)), resolve(t, s, repo(t, b))
	if first.ID == second.ID {
		t.Fatal("two different folders became one project")
	}
	if again := resolve(t, s, b); again.ID != second.ID {
		t.Fatal("the second folder changed project")
	}
}

func TestCleanRemote(t *testing.T) {
	for _, raw := range []string{
		"git@host:/srv/app.git", "ssh://git@host/srv/app.git", "ssh://git@host:22/srv/app", "https://me:token@HOST/srv/app.git/",
	} {
		if got := cleanRemote(raw); got != "host/srv/app" {
			t.Errorf("cleanRemote(%q) = %q", raw, got)
		}
	}
}
