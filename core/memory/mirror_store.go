package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"

	"github.com/zriyox/memrc/internal/claudefs"
	"github.com/zriyox/memrc/internal/db"
)

// seen is what we knew about Claude's files after the last pull.
type seen struct {
	files     map[string]seenFile
	indexes   map[string]claudefs.Stamp
	takenOver bool // Claude's own memory is off and ours is in charge
}

type seenFile struct {
	claudefs.Stamp
	memoryID string
	hash     string // what the file said
}

func loadSeen(ctx context.Context, q db.Q) (seen, error) {
	s := seen{files: map[string]seenFile{}, indexes: map[string]claudefs.Stamp{}}
	rows, err := q.QueryContext(ctx, `SELECT path, memory_id, mtime, size, hash FROM claude_file
		UNION ALL SELECT path, '', mtime, size, '' FROM claude_index`)
	if err != nil {
		return s, db.Explain(err)
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		var f seenFile
		if err := rows.Scan(&path, &f.memoryID, &f.MTime, &f.Size, &f.hash); err != nil {
			return s, err
		}
		if f.memoryID == "" {
			s.indexes[path] = f.Stamp
		} else {
			s.files[path] = f
		}
	}
	if err := rows.Err(); err != nil {
		return s, db.Explain(err)
	}
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent WHERE id = 'claude' AND state <> 'off')`).Scan(&s.takenOver)
	return s, db.Explain(err)
}

// differs is the cheap check that lets most commands skip the rest.
func (s seen) differs(folders []claudefs.Folder) bool {
	for _, f := range folders {
		if s.indexes[f.IndexPath()] != f.Index {
			return true
		}
		for path, stamp := range f.Files {
			if f, ok := s.files[path]; ok && f.Stamp == stamp || !ok && s.repeat(path, stamp) {
				continue
			}
			return true
		}
		if _, gone := s.under(f); len(gone) > 0 && !s.takenOver {
			return true
		}
	}
	return false
}

// repeat is true for a file we already found to say the same as another. Those
// have no memory of their own, so their stamps are kept with the indexes'.
func (s seen) repeat(path string, stamp claudefs.Stamp) bool {
	old, ok := s.indexes[path]
	return ok && old == stamp
}

// under says how many files we knew in a folder and which of them are gone.
func (s seen) under(f claudefs.Folder) (had int, gone []string) {
	for path := range s.files {
		if filepath.Dir(path) != f.Dir {
			continue
		}
		had++
		if _, ok := f.Files[path]; !ok {
			gone = append(gone, path)
		}
	}
	slices.Sort(gone)
	return had, gone
}

func saveFile(ctx context.Context, tx *sql.Tx, path string, f seenFile) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO claude_file (path, memory_id, mtime, size, hash) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (path) DO UPDATE SET mtime = excluded.mtime, size = excluded.size, hash = excluded.hash`,
		path, f.memoryID, f.MTime, f.Size, f.hash)
	return err
}

func forgetFile(ctx context.Context, tx *sql.Tx, path string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM claude_file WHERE path = ?`, path)
	return err
}

func saveIndex(ctx context.Context, tx *sql.Tx, path string, s claudefs.Stamp) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO claude_index (path, mtime, size) VALUES (?, ?, ?)
		ON CONFLICT (path) DO UPDATE SET mtime = excluded.mtime, size = excluded.size`, path, s.MTime, s.Size)
	return err
}

const claudeDirsKey = "claude_dirs"

// claudeDirs finds Claude's folders and remembers any new one.
func (s *Service) claudeDirs(ctx context.Context) ([]string, error) {
	saved, err := s.ClaudeDirs(ctx)
	if err != nil {
		return nil, err
	}
	dirs := claudefs.Find(saved)
	if len(dirs) == len(saved) {
		return dirs, nil
	}
	return dirs, s.saveClaudeDirs(ctx, dirs)
}

// ClaudeDirs lists the Claude folders memrc knows.
func (s *Service) ClaudeDirs(ctx context.Context) ([]string, error) {
	var raw string
	err := s.db.Read().QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, claudeDirsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, db.Explain(err)
	}
	var dirs []string
	return dirs, json.Unmarshal([]byte(raw), &dirs)
}

// AddClaudeDir tells memrc about a Claude folder it can't find by itself.
func (s *Service) AddClaudeDir(ctx context.Context, dir string) error {
	saved, err := s.ClaudeDirs(ctx)
	if err != nil || slices.Contains(saved, dir) {
		return err
	}
	return s.saveClaudeDirs(ctx, append(saved, dir))
}

func (s *Service) saveClaudeDirs(ctx context.Context, dirs []string) error {
	raw, err := json.Marshal(dirs)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, claudeDirsKey, string(raw))
		return err
	})
}
