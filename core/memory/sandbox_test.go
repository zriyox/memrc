package memory

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/inbox"
)

// sandboxed returns the same database twice: as a sandboxed agent sees it, and
// as everyone else does.
func sandboxed(t *testing.T) (in, out *Service, dir string) {
	t.Helper()
	top, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HOME", top)
	t.Setenv("MEMRC_INBOX", filepath.Join(top, "inbox"))
	out = setup(t)
	dir = filepath.Join(top, "app")
	os.MkdirAll(dir, 0o755)
	path := out.db.Path()
	os.Chmod(path, 0o400)
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	os.Chmod(path, 0o600)
	t.Cleanup(func() { d.Close() })
	return New(d), out, dir
}

func collect(t *testing.T, s *Service) {
	t.Helper()
	if err := inbox.Each(os.Getenv("MEMRC_INBOX"), func(b []byte) error { return s.Take(ctx, b) }); err != nil {
		t.Fatal(err)
	}
}

func TestSavingFromASandbox(t *testing.T) {
	in, out, dir := sandboxed(t)
	r, err := in.Add(ctx, Draft{Title: "from a worker", Dir: dir, Agent: "codex"}, AddMode{})
	if err != nil || r.Status != Queued {
		t.Fatalf("got %+v, %v", r, err)
	}
	if all, _ := out.List(ctx, Filter{}); len(all) != 0 {
		t.Fatal("it was stored before leaving the sandbox")
	}
	for range 2 { // a second run must not store it again
		collect(t, out)
	}
	all, _ := out.List(ctx, Filter{})
	if len(all) != 1 || all[0].Agent != "codex" || all[0].ProjectID == "" {
		t.Fatalf("got %+v", all)
	}
	if again, err := in.Add(ctx, Draft{Title: "from a worker", Dir: dir, ProjectID: all[0].ProjectID}, AddMode{}); err != nil || again.Status != Same {
		t.Fatalf("saying it again: %+v, %v", again, err)
	}
}

func TestForgettingFromASandbox(t *testing.T) {
	in, out, _ := sandboxed(t)
	add(t, out, Draft{Title: "wrong", Global: true}, AddMode{})
	if _, err := in.Archive(ctx, "m1", "codex"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Archive(ctx, "m9", "codex"); !errors.Is(err, ErrNotFound) {
		t.Errorf("one that isn't there: %v", err)
	}
	collect(t, out)
	if m := get(t, out, "m1"); m.State != Archived {
		t.Fatalf("it's still %s", m.State)
	}
}

func TestSandboxThatCanWriteNothingSaysSo(t *testing.T) {
	in, _, dir := sandboxed(t)
	t.Setenv("MEMRC_INBOX", filepath.Join(dir, "missing", "inbox"))
	if r, err := in.Add(ctx, Draft{Title: "x", Dir: dir}, AddMode{}); err == nil {
		t.Fatalf("claimed to have saved it: %+v", r)
	}
}

func TestOpenInboxIsNotTrusted(t *testing.T) {
	_, out, dir := sandboxed(t)
	folder := os.Getenv("MEMRC_INBOX")
	os.Mkdir(folder, 0o777)
	os.Chmod(folder, 0o777)
	os.WriteFile(filepath.Join(folder, "1.json"), []byte(`{"draft":{"Title":"planted","Dir":"`+dir+`"}}`), 0o644)
	if err := inbox.Each(os.Getenv("MEMRC_INBOX"), func(b []byte) error { return out.Take(ctx, b) }); err == nil {
		t.Error("no complaint")
	}
	if all, _ := out.List(ctx, Filter{}); len(all) != 0 {
		t.Fatal("took a note from a folder anyone can write to")
	}
}

func TestReadingFromASandboxCounts(t *testing.T) {
	in, out, _ := sandboxed(t)
	if err := in.MarkUsed(ctx, []string{"one", "two"}, Reader{}); err != nil {
		t.Fatal(err)
	}
	collect(t, out)
	if got, err := out.Stats(ctx); err != nil || got.UsedThisWeek != 2 {
		t.Errorf("got %+v, %v", got, err)
	}
	os.Setenv("MEMRC_INBOX", "/nowhere/at/all")
	if err := in.MarkUsed(ctx, []string{"one"}, Reader{}); err != nil {
		t.Errorf("counting got in the way: %v", err)
	}
}
