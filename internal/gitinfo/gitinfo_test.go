package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBranchIsTheOneCheckedOut(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=A", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if got := Branch(ctx, dir); got != "" {
		t.Errorf("no repository: %q", got)
	}
	run("init", "-q", "-b", "feat/keys")
	run("commit", "-q", "--allow-empty", "-m", "first")
	if got := Branch(ctx, dir); got != "feat/keys" {
		t.Errorf("got %q", got)
	}
	run("checkout", "-q", "--detach")
	if got := Branch(ctx, dir); got != "" {
		t.Errorf("a commit by itself is no branch: %q", got)
	}
}

func TestEverHadMany(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=A", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("a.txt", "first")
	run("add", "-A")
	run("commit", "-qm", "one")
	first := run("rev-parse", "HEAD:a.txt")
	write("a.txt", "second")
	run("commit", "-qam", "two")
	second := run("rev-parse", "HEAD:a.txt")
	never := strings.Repeat("0", len(first))
	got := EverHadMany(ctx, dir, []string{first, second, never})
	if !got[first] || !got[second] || got[never] {
		t.Errorf("got %v", got)
	}
}
