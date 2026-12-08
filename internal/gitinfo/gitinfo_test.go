package gitinfo

import (
	"context"
	"os/exec"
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
