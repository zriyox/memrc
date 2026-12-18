// Package commit ties a memory to the code it's about, so it's noticed when the
// code has moved on.
package commit

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/zriyox/memrc/internal/gitinfo"
	"github.com/zriyox/memrc/internal/teamapi"
)

// State is how what a memory says compares with the code that's here.
type State string

// States. An empty one means nobody could tell.
const (
	Fresh  State = "fresh"
	Stale  State = "stale"  // the code was changed since
	Absent State = "absent" // the code here never was like that
)

// Label is what agents are told, empty when there's nothing to say.
func (s State) Label() string {
	switch s {
	case Stale:
		return "[the code has changed since, check it first]"
	case Absent:
		return "[your code doesn't have this change]"
	}
	return ""
}

// maxFiles is how many files one memory can be about.
const maxFiles = 8

// mention matches anything in a text that could be the path of a file.
var mention = regexp.MustCompile(`[\p{L}\p{N}_@+][\p{L}\p{N}_@+./-]*\.[A-Za-z][A-Za-z0-9]{0,9}`)

// Here marks what a text is about: the files it mentions, as they are now. It
// returns nil if it mentions none.
func Here(ctx context.Context, dir, text string) (*teamapi.Mark, error) {
	words := mention.FindAllString(text, -1)
	if len(words) == 0 {
		return nil, nil
	}
	tracked, err := gitinfo.Tracked(ctx, dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, w := range words {
		if f := find(tracked, w); f != "" && !slices.Contains(files, f) && len(files) < maxFiles {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	sums, err := gitinfo.Hashes(ctx, dir, files)
	if err != nil || len(sums) == 0 {
		return nil, err
	}
	return &teamapi.Mark{Commit: gitinfo.Head(ctx, dir), Files: sums}, nil
}

// find is the one file a word can mean. A name that several share means none.
func find(tracked []string, word string) string {
	word = path.Clean(word)
	found := ""
	for _, f := range tracked {
		if f == word {
			return f
		}
		if strings.HasSuffix(f, "/"+word) {
			if found != "" {
				return ""
			}
			found = f
		}
	}
	return found
}

// Check compares a mark with the code in dir.
func Check(ctx context.Context, dir string, m teamapi.Mark) (State, error) {
	all, err := CheckAll(ctx, dir, []teamapi.Mark{m})
	if err != nil {
		return "", err
	}
	return all[0], nil
}

// CheckAll is Check for many at once, which is much faster.
func CheckAll(ctx context.Context, dir string, marks []teamapi.Mark) ([]State, error) {
	var files []string
	for _, m := range marks {
		for f := range m.Files {
			if path.IsAbs(f) || !localPath(f) {
				continue // someone else wrote this; don't go looking outside
			}
			files = append(files, f)
		}
	}
	now, err := gitinfo.Hashes(ctx, dir, files)
	if err != nil {
		return nil, err
	}
	out := make([]State, len(marks))
	var blobs map[string]bool
	var asks []string
	var each []int
	for i, m := range marks {
		out[i] = Fresh
		for f, was := range m.Files {
			if now[f] == was {
				continue
			}
			if blobs == nil {
				if blobs, err = gitinfo.Blobs(ctx, dir); err != nil {
					return nil, err
				}
			}
			if blobs[was] && now[f] == "" {
				continue // it only goes by another name now
			}
			asks, each = append(asks, was), append(each, i)
		}
	}
	if len(asks) > 0 {
		had := gitinfo.EverHadMany(ctx, dir, asks)
		for k, i := range each {
			if had[asks[k]] {
				out[i] = Stale
			} else if out[i] == Fresh {
				out[i] = Absent
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func localPath(f string) bool {
	c := path.Clean(f)
	return c != ".." && !strings.HasPrefix(c, "../") && !strings.ContainsAny(f, "\n\\")
}
