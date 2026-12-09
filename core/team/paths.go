package team

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
)

// A path on one computer means nothing on another: the code is somewhere else,
// and Windows writes it differently. So what goes to the team says which
// repository a file is in, ${repo:acme/shop}/src/price.go, the way an editor's
// settings say ${workspaceFolder}, and each computer puts its own folder back.
// What's outside every repository can't be found elsewhere anyway: it goes from
// home on, ~/Downloads/a.mp4, so nobody's user name goes along.

// A user name, or a part of a path, ends where a sentence would: 刘权 is a
// name, "，" isn't.
const pathChars = "[^\\\\/\\s\"'`，。、；：！？（）「」『』【】《》,;<>|]"

var (
	// /Users/Ann on a Mac. Git Bash on Windows calls C:\Users\Ann /c/Users/Ann,
	// and WSL /mnt/c/Users/Ann. Not inside an address like https://host/Users/12.
	macHome     = regexp.MustCompile("(^|[^\\w./:-])(?:/mnt)?(?:/[A-Za-z])?/Users/" + pathChars + "+")
	windowsHome = regexp.MustCompile("(?i)\\b[a-z]:[\\\\/]+users(?:[\\\\/]+" + pathChars + "*)?")
	// What the team's server has in place of a repository's folder.
	repoMark = regexp.MustCompile(`\$\{repo:([a-z0-9._-]+/[a-z0-9._-]+)\}`)
	drive    = regexp.MustCompile(`^([A-Za-z]):[\\/]`)
	slashes  = regexp.MustCompile(`[\\/]+`)
)

// paths knows where the repositories the team shares are on this computer.
type paths struct{ roots []root }

type root struct {
	name    string // owner/repo
	dir     string
	pattern *regexp.Regexp
}

// pathsHere reads where the team's repositories are: the main folder of each,
// and the others it was seen in.
func pathsHere(ctx context.Context, q db.Q) (paths, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT r.name, p.root FROM team_repo r JOIN project p ON p.id = r.project_id WHERE ifnull(p.root, '') <> ''
		UNION
		SELECT r.name, substr(a.alias, 6) FROM team_repo r JOIN project_alias a ON a.project_id = r.project_id WHERE a.alias LIKE 'path:%'`)
	if err != nil {
		return paths{}, db.Explain(err)
	}
	defer rows.Close()
	var out paths
	for rows.Next() {
		var name, dir string
		if err := rows.Scan(&name, &dir); err != nil {
			return out, err
		}
		if dir = strings.TrimRight(dir, `\/`); len(dir) > 1 {
			out.roots = append(out.roots, root{name, dir, folderPattern(dir)})
		}
	}
	// The deepest first: a repository inside another is that one's.
	slices.SortStableFunc(out.roots, func(a, b root) int { return len(b.dir) - len(a.dir) })
	return out, rows.Err()
}

// folderPattern finds a folder however it's written: either slash, any case,
// and on Windows the way Git Bash and WSL write it, too.
func folderPattern(dir string) *regexp.Regexp {
	spell := func(d string) string {
		var parts []string
		for _, p := range slashes.Split(d, -1) {
			parts = append(parts, regexp.QuoteMeta(p))
		}
		return strings.Join(parts, `[\\/]+`)
	}
	all := []string{spell(dir)}
	if m := drive.FindStringSubmatch(dir); m != nil {
		rest := spell(dir[2:])
		all = append(all, `/(?:mnt/)?`+regexp.QuoteMeta(strings.ToLower(m[1]))+rest)
	}
	return regexp.MustCompile(`(?i)(?:` + strings.Join(all, "|") + `)((?:[\\/]+` + pathChars + `*)*)`)
}

// out is what the team gets to read.
func (p paths) out(s string) string {
	for _, r := range p.roots {
		s = replaceFolder(s, r)
	}
	return homeless(s)
}

// replaceFolder writes ${repo:name} for the folder, and what's inside it with
// forward slashes, like git does.
func replaceFolder(s string, r root) string {
	var b strings.Builder
	last := 0
	for _, m := range r.pattern.FindAllStringSubmatchIndex(s, -1) {
		start, end, rest := m[0], m[1], s[m[2]:m[3]]
		// Only a whole folder: not /x/shop inside /y/x/shop, nor /x/shop-old.
		if start > 0 && pathByte(s[start-1]) || rest == "" && end < len(s) && pathByte(s[end]) {
			continue
		}
		rest = strings.TrimRight(slashes.ReplaceAllString(rest, "/"), "/")
		b.WriteString(s[last:start])
		b.WriteString("${repo:" + r.name + "}" + rest)
		last = end
	}
	return b.String() + s[last:]
}

// pathByte is part of a name in a path, or a slash.
func pathByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(`\/.:-_`, c) >= 0
}

// in puts this computer's folders back, for the repositories it has. Those it
// doesn't have stay as they are: they still say which repository it is.
func (p paths) in(s string) string {
	return repoMark.ReplaceAllStringFunc(s, func(mark string) string {
		name := repoMark.FindStringSubmatch(mark)[1]
		var have []string
		for _, r := range p.roots {
			if r.name == name {
				have = append(have, r.dir)
			}
		}
		// Of several folders, one that's still there.
		for _, d := range have {
			if _, err := os.Stat(d); err == nil {
				return d
			}
		}
		if len(have) > 0 {
			return have[0]
		}
		return mark
	})
}

// homeless writes paths on someone's own computer from their home folder on:
// ~/work/shop instead of /Users/Ann/work/shop. The slashes stay as they were: a
// path on Windows is still one on Windows.
func homeless(s string) string {
	s = macHome.ReplaceAllString(s, "${1}~")
	s = windowsHome.ReplaceAllString(s, "~")
	// A home somewhere else, the way this computer spells it and with the
	// other slashes: Windows takes both.
	if h := home.User(); len(h) > 1 {
		for _, spelt := range []string{h, strings.ReplaceAll(h, "\\", "/"), strings.ReplaceAll(h, "/", "\\")} {
			s = strings.ReplaceAll(s, spelt, "~")
		}
	}
	return s
}
