package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/claudefs"
	"github.com/zriyox/memrc/internal/db"
)

// Import saves a lot of memories at once, skipping ones we have. It leaves one
// entry in the history, so it can be undone in one go.
func (s *Service) Import(ctx context.Context, drafts []Draft, who string) (n int, err error) {
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		b := batch{State: Live, Hash: map[string]string{}}
		for _, d := range drafts {
			if err := d.tidy(true); err != nil {
				return fmt.Errorf("import %q: %w", d.Title, err)
			}
			m := d.memory()
			ready, _, err := check(ctx, tx, m, true)
			if err != nil {
				return err
			}
			if !ready {
				continue
			}
			if err := insert(ctx, tx, &m); err != nil {
				return err
			}
			b.Hash[m.ID] = m.hash()
		}
		if n = len(b.Hash); n == 0 {
			return nil
		}
		_, err := event.Record(ctx, tx, event.Event{Kind: event.Import, Actor: who, Note: fmt.Sprint(n), After: b.json()})
		return err
	})
	return n, err
}

// Unshared lists the project memories saved since memrc took Claude over, which
// Claude has no file for. What was imported from another agent doesn't count:
// Claude never had it.
func (s *Service) Unshared(ctx context.Context) ([]Memory, error) {
	return many(ctx, s.db.Read(), `WHERE state <> 'archived' AND id NOT IN (SELECT memory_id FROM claude_file)
		AND project_id IN (SELECT id FROM project WHERE root IS NOT NULL)
		AND id IN (SELECT memory_id FROM event WHERE kind = 'add'
			AND at >= (SELECT min(at) FROM takeover_change WHERE agent = 'claude'))
		ORDER BY num`)
}

// WriteBack gives Claude what was saved while memrc managed it, so nothing is
// lost when that stops. It only ever adds files.
func (s *Service) WriteBack(ctx context.Context) (int, error) {
	fresh, err := s.Unshared(ctx)
	if err != nil || len(fresh) == 0 {
		return 0, err
	}
	dirs, err := s.claudeDirs(ctx)
	if err != nil {
		return 0, err
	}
	if len(dirs) == 0 {
		// A Claude that never remembered anything has no memory folders yet, and
		// is just as much a place to put them.
		if fresh := claudefs.Fresh(); fresh != "" {
			dirs = []string{fresh}
		}
	}
	if len(dirs) == 0 {
		return 0, errors.New("can't find Claude's folder")
	}
	home := mainDir(dirs)
	projects := project.New(s.db)
	for _, m := range fresh {
		p, err := projects.Get(ctx, m.ProjectID)
		if err != nil {
			return 0, err
		}
		dir := filepath.Join(home, "projects", project.ClaudeFolder(p.Root), "memory")
		f, err := claudefs.Add(dir, claudefs.Doc{
			Name: "memrc-" + m.Ref(), Description: m.Summary, Kind: m.Kind, Body: m.Body, Thread: m.Thread,
		}, m.Title)
		if err != nil {
			return 0, err
		}
		if err := s.adopt(ctx, f, m); err != nil {
			return 0, err
		}
	}
	return len(fresh), nil
}

// mainDir is the Claude folder with the most memories.
func mainDir(dirs []string) string {
	best, most := dirs[0], -1
	for _, dir := range dirs {
		n := 0
		for _, f := range claudefs.Scan([]string{dir}) {
			n += len(f.Files)
		}
		if n > most {
			best, most = dir, n
		}
	}
	return best
}

// adopt notes that a file is m's, so reading it later isn't mistaken for news.
func (s *Service) adopt(ctx context.Context, path string, m Memory) error {
	folder := filepath.Dir(path)
	for _, f := range claudefs.Scan([]string{filepath.Dir(filepath.Dir(filepath.Dir(folder)))}) {
		if f.Dir != folder {
			continue
		}
		doc, err := claudefs.Read(path)
		if err != nil {
			return err
		}
		file := seenFile{Stamp: f.Files[path], memoryID: m.ID, hash: fromDoc(doc, f.Titles()[filepath.Base(path)], f.Files[path]).said()}
		return s.db.Tx(ctx, func(tx *sql.Tx) error { return saveFile(ctx, tx, path, file) })
	}
	return fmt.Errorf("%s vanished", path)
}

// errRollback undoes a trial run.
var errRollback = errors.New("just trying")

// TryOut saves a memory, reads it back and leaves no trace. It returns how many
// memories there are.
func (s *Service) TryOut(ctx context.Context) (n int, err error) {
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM memory WHERE state <> 'archived'`).Scan(&n); err != nil {
			return err
		}
		m := Draft{Title: "memrc self-test", Global: true}.memory()
		if err := insert(ctx, tx, &m); err != nil {
			return err
		}
		back, err := byRef(ctx, tx, m.Ref())
		if err != nil {
			return err
		}
		if back.Title != m.Title {
			return errors.New("what was read isn't what was written")
		}
		return errRollback
	})
	if errors.Is(err, errRollback) {
		err = nil
	}
	return n, db.Explain(err)
}
