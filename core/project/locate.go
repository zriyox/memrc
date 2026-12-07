package project

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zriyox/memrc/internal/home"
)

// Place is what a folder turns out to be, judging only by files on disk.
type Place struct {
	Root    string            // the main checkout, or the folder itself
	Remotes map[string]string // remote name to "host/owner/repo"
	IsGit   bool
}

// Locate works out which project dir belongs to. Every worktree and subfolder
// of a repository gives the same answer. A folder that can't be a project, such
// as the home directory, gives an empty Root.
func Locate(dir string) (Place, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Place{}, err
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for at := dir; !tooBroad(at); at = filepath.Dir(at) {
		if place, ok := gitPlace(at); ok {
			return place, nil
		}
	}
	if tooBroad(dir) {
		return Place{}, nil
	}
	return Place{Root: dir}, nil
}

// tooBroad is true for the home directory and everything above it. Treating
// one of those as a project would swallow every other project.
func tooBroad(dir string) bool {
	if dir == filepath.Dir(dir) {
		return true
	}
	top := home.User()
	if top == "" {
		return false
	}
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	return top == dir || strings.HasPrefix(top, dir+string(filepath.Separator))
}

// gitPlace reads .git itself instead of running git, which would be slower and
// might not be installed.
func gitPlace(dir string) (Place, bool) {
	dot := filepath.Join(dir, ".git")
	info, err := os.Stat(dot)
	if err != nil {
		return Place{}, false
	}
	if info.IsDir() {
		return Place{Root: dir, Remotes: remotes(dot), IsGit: true}, true
	}
	// A worktree or submodule: .git is a file pointing at the real one.
	gitDir, ok := pointer(dot, "gitdir:")
	if !ok {
		return Place{}, false
	}
	common, isWorktree := pointer(filepath.Join(gitDir, "commondir"), "")
	if !isWorktree {
		return Place{Root: dir, Remotes: remotes(gitDir), IsGit: true}, true
	}
	root := common
	if filepath.Base(common) == ".git" {
		root = filepath.Dir(common)
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return Place{Root: root, Remotes: remotes(common), IsGit: true}, true
}

// pointer reads a file holding a single path, relative to the file itself.
func pointer(file, prefix string) (string, bool) {
	body, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(body)), prefix)
	if target = strings.TrimSpace(target); !ok || target == "" {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(file), target)
	}
	return filepath.Clean(target), true
}

var remoteHeader = regexp.MustCompile(`^\[remote "(.+)"\]$`)

func remotes(gitDir string) map[string]string {
	f, err := os.Open(filepath.Join(gitDir, "config"))
	if err != nil {
		return nil
	}
	defer f.Close()
	found, name := map[string]string{}, ""
	for lines := bufio.NewScanner(f); lines.Scan(); {
		line := strings.TrimSpace(lines.Text())
		if strings.HasPrefix(line, "[") {
			name = ""
			if m := remoteHeader.FindStringSubmatch(line); m != nil {
				name = m[1]
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && name != "" && strings.TrimSpace(key) == "url" && found[name] == "" {
			found[name] = cleanRemote(strings.TrimSpace(value))
		}
	}
	return found
}

var scpStyle = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):/*(.+)$`)

// cleanRemote makes the different ways to write one address equal, and drops
// any user name or token in it.
func cleanRemote(raw string) string {
	path := strings.Trim(raw, `"`)
	if u, err := url.Parse(path); err == nil && u.Host != "" {
		path = strings.ToLower(u.Hostname()) + u.Path
	} else if m := scpStyle.FindStringSubmatch(path); m != nil {
		path = strings.ToLower(m[1]) + "/" + m[2]
	}
	return strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
}

// mainRemote is the address that identifies a repository: origin, or the only
// one there is. With several and no origin it's anyone's guess, so there isn't
// one.
func (p Place) mainRemote() string {
	if r := p.Remotes["origin"]; r != "" {
		return r
	}
	if len(p.Remotes) == 1 {
		for _, r := range p.Remotes {
			return r
		}
	}
	return ""
}
