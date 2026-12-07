package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/db"
)

func TestFindsAClaudeThatRemembersNothingYet(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	d, err := db.Open(filepath.Join(home, ".memrc", "memrc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s := New(d, filepath.Join(home, ".memrc"), memory.New(d), project.New(d))
	claude := func() string {
		all, err := s.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return all[0].State
	}
	if got := claude(); got != Missing {
		t.Fatalf("without Claude it's %q", got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".claude", "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := claude(); got != Off {
		t.Fatalf("with a new Claude it's %q", got)
	}
}
