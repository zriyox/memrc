package secret

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
)

const maxFile = 1 << 20

// Place is where a key was found.
type Place struct {
	Path  string
	Line  int
	Param string // "name PARAM", when looking for all of them
}

// FindOld lists files that have a parameter's current value written in them:
// in every project memrc knows, and in the usual places in the home folder.
func (s *Service) FindOld(ctx context.Context, ref, name string) ([]Place, error) {
	id, err := idOf(ctx, s.db.Read(), ref)
	if err != nil {
		return nil, err
	}
	p, err := param(ctx, s.db.Read(), id, name)
	if err != nil || !p.secret() {
		return nil, err
	}
	v, err := s.vault(ctx)
	if err != nil {
		return nil, err
	}
	value, err := s.value(ctx, v, p)
	if err != nil {
		return nil, err
	}
	defer wipe([][]byte{value})
	if len(value) < minMask {
		return nil, nil // it would be everywhere
	}
	roots, err := projectRoots(ctx, s.db.Read())
	if err != nil {
		return nil, err
	}
	return search(ctx, files(ctx, roots), map[string][]byte{"": value}), ctx.Err()
}

// CheckFiles looks for any key at all in these files.
func (s *Service) CheckFiles(ctx context.Context, paths []string) ([]Place, error) {
	rows, err := scanRows(ctx, s.db.Read(), `WHERE cipher IS NOT NULL`)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	v, err := s.vault(ctx)
	if err != nil {
		return nil, err
	}
	values := map[string][]byte{}
	for _, r := range rows {
		value, err := v.Open(r.cipher, bind(r.secretID, r.name))
		if err != nil {
			return nil, err
		}
		defer clear(value)
		x, err := s.get(ctx, r.secretID)
		if err != nil {
			return nil, err
		}
		if len(value) >= 6 {
			values[x.Name+" "+r.name] = value
		}
	}
	ch := make(chan string, len(paths))
	for _, p := range paths {
		ch <- p
	}
	close(ch)
	return search(ctx, ch, values), ctx.Err()
}

func projectRoots(ctx context.Context, q db.Q) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT root FROM project WHERE root IS NOT NULL ORDER BY root`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var roots []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, err
		}
		// Sorted, so a folder comes somewhere after one it's inside of.
		if !slices.ContainsFunc(roots, func(top string) bool { return strings.HasPrefix(r, top+string(filepath.Separator)) }) {
			roots = append(roots, r)
		}
	}
	return roots, rows.Err()
}

var skipDirs = []string{".git", "node_modules", "Library", ".Trash"}

// files sends every file worth looking at.
func files(ctx context.Context, roots []string) <-chan string {
	out := make(chan string, 256)
	go func() {
		defer close(out)
		for _, pattern := range []string{".zshrc", ".zprofile", ".zshenv", ".bashrc", ".bash_profile", ".profile", ".env*", ".*.env"} {
			found, _ := filepath.Glob(filepath.Join(home.User(), pattern))
			for _, p := range found {
				out <- p
			}
		}
		for _, root := range roots {
			filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
				switch {
				case ctx.Err() != nil:
					return filepath.SkipAll
				case err != nil:
					return nil
				case e.IsDir() && slices.Contains(skipDirs, e.Name()):
					return filepath.SkipDir
				case e.Type().IsRegular():
					out <- path
				}
				return nil
			})
		}
	}()
	return out
}

// search looks for values in files, a few at a time.
func search(ctx context.Context, paths <-chan string, values map[string][]byte) []Place {
	var mu sync.Mutex
	var wg sync.WaitGroup
	var found []Place
	for range min(8, runtime.NumCPU()) {
		wg.Go(func() {
			for path := range paths {
				if ctx.Err() != nil {
					continue
				}
				hits := look(path, values)
				mu.Lock()
				found = append(found, hits...)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	slices.SortFunc(found, func(a, b Place) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return found
}

func look(path string, values map[string][]byte) (hits []Place) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil
	}
	body, err := os.ReadFile(path)
	if err != nil || bytes.IndexByte(body[:min(len(body), 8000)], 0) >= 0 {
		return nil
	}
	for label, value := range values {
		if at := bytes.Index(body, value); at >= 0 {
			hits = append(hits, Place{path, bytes.Count(body[:at], []byte{'\n'}) + 1, label})
		}
	}
	return hits
}
