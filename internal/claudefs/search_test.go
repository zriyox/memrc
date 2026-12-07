package claudefs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSearchFindsMovedFolders(t *testing.T) {
	root := canonical(t.TempDir())
	t.Setenv("HOME", root)
	plant := func(path string) string {
		dir := filepath.Join(root, path)
		os.MkdirAll(filepath.Join(dir, "projects"), 0o755)
		os.WriteFile(filepath.Join(dir, ".claude.json"), nil, 0o600)
		return dir
	}
	one, two := plant(".tool/claude/accounts/1/config"), plant(".claude-work")
	plant("Documents/.claude-copy")                        // not hidden at the top
	plant(".tool/node_modules/claude")                     // boring
	plant(".a/b/c/d/e/too/deep")                           // too deep
	os.MkdirAll(filepath.Join(root, ".x/projects"), 0o755) // someone else's
	got := Search(context.Background())
	if len(got) != 2 || got[0] != two || got[1] != one {
		t.Errorf("got %v", got)
	}
}
