// Package claudefs reads the memory files Claude Code keeps. It never changes
// one: those files are the user's, and they're the way back if memrc is removed.
package claudefs

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/zriyox/memrc/internal/home"
)

const indexName = "MEMORY.md"

// Find lists the folders Claude keeps its files in: the ones we already know,
// the one Claude says it's using, and the usual one. Codex and the desktop app
// don't get Claude's environment, which is why the known ones must be saved.
func Find(saved []string) []string {
	var dirs []string
	for _, dir := range saved {
		dir = canonical(dir)
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range []string{home.Claude(), filepath.Join(home.User(), ".claude")} {
		if !filepath.IsAbs(dir) {
			continue
		}
		dir = canonical(dir)
		hits, _ := filepath.Glob(filepath.Join(escape(dir), "projects", "*", "memory"))
		if len(hits) > 0 && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// Fresh is the folder of a Claude that hasn't remembered anything yet, empty if
// there's none.
func Fresh() string {
	for _, dir := range []string{home.Claude(), filepath.Join(home.User(), ".claude")} {
		for _, name := range []string{"settings.json", "projects"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil && filepath.IsAbs(dir) {
				return canonical(dir)
			}
		}
	}
	return ""
}

// canonical makes two ways to reach one folder look the same.
func canonical(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return filepath.Clean(dir)
}

var special = regexp.MustCompile(`[*?\[\\]`)

func escape(path string) string { return special.ReplaceAllString(path, `\$0`) }

// Stamp tells whether a file changed since we last looked.
type Stamp struct{ MTime, Size int64 }

// Folder is one project's memory folder.
type Folder struct {
	Dir   string           // where the files are
	Name  string           // what Claude calls the project
	Files map[string]Stamp // full path of each memory
	Index Stamp            // zero if there's no index
}

// IndexPath is where the folder's index is, or would be.
func (f Folder) IndexPath() string { return filepath.Join(f.Dir, indexName) }

// Scan lists every memory folder under these Claude folders. A folder that
// can't be read is left out, which is different from being empty.
func Scan(dirs []string) []Folder {
	var all []Folder
	for _, dir := range dirs {
		projects, _ := os.ReadDir(filepath.Join(dir, "projects"))
		for _, p := range projects {
			f := Folder{Dir: filepath.Join(dir, "projects", p.Name(), "memory"), Name: p.Name(), Files: map[string]Stamp{}}
			entries, err := os.ReadDir(f.Dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				f.add(e)
			}
			all = append(all, f)
		}
	}
	return all
}

func (f *Folder) add(e os.DirEntry) {
	name := e.Name()
	if !strings.HasSuffix(name, ".md") || strings.HasPrefix(name, ".") {
		return
	}
	info, err := os.Stat(filepath.Join(f.Dir, name))
	if err != nil {
		// It's there, we just can't look at it. That's not the same as deleted.
		if name != indexName {
			f.Files[filepath.Join(f.Dir, name)] = Stamp{}
		}
		return
	}
	if !info.Mode().IsRegular() {
		return
	}
	stamp := Stamp{MTime: info.ModTime().UnixNano(), Size: info.Size()}
	if name == indexName {
		f.Index = stamp
		return
	}
	f.Files[filepath.Join(f.Dir, name)] = stamp
}

var indexLine = regexp.MustCompile(`^\s*[-*]\s+\[(.+?)\]\(([^)]+\.md)\)`)

// Titles reads the index: file name to title.
func (f Folder) Titles() map[string]string {
	titles := map[string]string{}
	file, err := os.Open(f.IndexPath())
	if err != nil {
		return titles
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if m := indexLine.FindStringSubmatch(lines.Text()); m != nil {
			titles[m[2]] = m[1]
		}
	}
	return titles
}

var cwdField = regexp.MustCompile(`"cwd":("(?:[^"\\]|\\.)*")`)

// Roots lists the folders this project's chats were started in. Claude's name
// for a project can't be turned back into a path, but the chats say it.
func (f Folder) Roots() []string {
	chats, _ := filepath.Glob(filepath.Join(escape(filepath.Dir(f.Dir)), "*.jsonl"))
	sort.Strings(chats)
	var roots []string
	for _, chat := range chats[:min(len(chats), 20)] {
		file, err := os.Open(chat)
		if err != nil {
			continue
		}
		head, _ := io.ReadAll(io.LimitReader(file, 64<<10))
		file.Close()
		m := cwdField.FindSubmatch(head)
		if m == nil {
			continue
		}
		if dir, err := strconv.Unquote(string(m[1])); err == nil && !slices.Contains(roots, dir) {
			roots = append(roots, dir)
		}
	}
	return roots
}
