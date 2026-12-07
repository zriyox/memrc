package claudefs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zriyox/memrc/internal/home"
)

// depth is how far below the home folder Search looks. Programs that switch
// between accounts put Claude's folder somewhere like ~/.tool/claude/accounts/1/config.
const depth = 5

var boring = []string{"node_modules", ".git", ".Trash", "cache", "Cache", "Caches", ".cache", ".npm", ".cargo", ".rustup", ".m2", ".gradle", ".docker", "extensions", "site-packages"}

// Search looks for Claude's folders in the hidden folders at home. It can take a
// second, so it isn't for hooks.
func Search(ctx context.Context) []string {
	var found []string
	var look func(dir string, level int)
	look = func(dir string, level int) {
		entries, err := os.ReadDir(dir)
		if err != nil || ctx.Err() != nil {
			return
		}
		if claudes(entries) {
			found = append(found, canonical(dir))
			return
		}
		if level == depth {
			return
		}
		for _, e := range entries {
			if !e.IsDir() || slices.Contains(boring, e.Name()) {
				continue
			}
			look(filepath.Join(dir, e.Name()), level+1)
		}
	}
	// One in the home folder itself would be ~/.claude, which Find knows.
	root, _ := os.ReadDir(home.User())
	for _, e := range root {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".") && !slices.Contains(boring, e.Name()) {
			look(filepath.Join(home.User(), e.Name()), 1)
		}
	}
	return found
}

// claudes says whether a folder is one of Claude's. With CLAUDE_CONFIG_DIR set,
// it keeps .claude.json in there too.
func claudes(entries []os.DirEntry) bool {
	var state, projects bool
	for _, e := range entries {
		state = state || e.Name() == ".claude.json"
		projects = projects || e.Name() == "projects" && e.IsDir()
	}
	return state && projects
}
