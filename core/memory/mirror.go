package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/claudefs"
	"github.com/zriyox/memrc/internal/text"
)

// manyAtOnce is how many new files become a single "import" in the history
// instead of one line each.
const manyAtOnce = 20

// PullReport says what reading Claude's memories changed.
type PullReport struct {
	Added, Updated, Archived int
	Repeats                  []string // files that say the same as another
	Unreadable               []string // files we couldn't make sense of
	Vanished                 []string // folders that lost most of their files
}

// Pull reads Claude's memory files into the database. The files themselves are
// never touched.
func (s *Service) Pull(ctx context.Context) (PullReport, error) {
	if s.db.ReadOnly() {
		return PullReport{}, nil
	}
	dirs, err := s.claudeDirs(ctx)
	if err != nil {
		return PullReport{}, err
	}
	folders := claudefs.Scan(dirs)
	seen, err := loadSeen(ctx, s.db.Read())
	if err != nil || !seen.differs(folders) {
		return PullReport{}, err
	}
	var p pull
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		// Another process may have pulled while we waited, so look again.
		seen, err := loadSeen(ctx, tx)
		if err != nil {
			return err
		}
		p = pull{tx: tx, seen: seen, projects: map[string]string{}, batch: batch{State: Live, Hash: map[string]string{}}}
		return p.run(ctx, folders)
	})
	return p.report, err
}

// pull is one run of Pull, inside its transaction.
type pull struct {
	tx       *sql.Tx
	seen     seen
	projects map[string]string // folder name to project ID
	bulk     bool              // record one import instead of many additions
	batch    batch
	report   PullReport
}

func (p *pull) run(ctx context.Context, folders []claudefs.Folder) error {
	fresh := 0
	for _, f := range folders {
		for path := range f.Files {
			if _, ok := p.seen.files[path]; !ok && p.seen.indexes[path].Size == 0 {
				fresh++
			}
		}
	}
	p.bulk = len(p.seen.files) == 0 || fresh > manyAtOnce
	for _, f := range folders {
		if err := p.folder(ctx, f); err != nil {
			return fmt.Errorf("read %s: %w", f.Dir, err)
		}
	}
	if len(p.batch.Hash) == 0 {
		return nil
	}
	_, err := event.Record(ctx, p.tx, event.Event{
		Kind: event.Import, Actor: "claude", Note: fmt.Sprint(len(p.batch.Hash)), After: p.batch.json(),
	})
	return err
}

func (p *pull) folder(ctx context.Context, f claudefs.Folder) error {
	titlesChanged := p.seen.indexes[f.IndexPath()] != f.Index
	titles := f.Titles()
	for _, path := range slices.Sorted(maps.Keys(f.Files)) {
		stamp := f.Files[path]
		old, known := p.seen.files[path]
		if known && old.Stamp == stamp && !titlesChanged || !known && p.seen.repeat(path, stamp) {
			continue
		}
		doc, err := claudefs.Read(path)
		if err != nil {
			p.report.Unreadable = append(p.report.Unreadable, path)
			continue
		}
		file := seenFile{Stamp: stamp, memoryID: old.memoryID}
		m := fromDoc(doc, titles[filepath.Base(path)], stamp)
		file.hash = m.said()
		if known {
			err = p.changed(ctx, path, old, file, m)
		} else {
			err = p.added(ctx, f, path, file, m)
		}
		if err != nil {
			return err
		}
	}
	if titlesChanged {
		if err := saveIndex(ctx, p.tx, f.IndexPath(), f.Index); err != nil {
			return err
		}
	}
	return p.missing(ctx, f)
}

func (p *pull) added(ctx context.Context, f claudefs.Folder, path string, file seenFile, m Memory) error {
	id, err := p.project(ctx, f)
	if err != nil {
		return err
	}
	m.ProjectID = id
	if _, err := twin(ctx, p.tx, m); err == nil {
		p.report.Repeats = append(p.report.Repeats, path)
		return saveIndex(ctx, p.tx, path, file.Stamp)
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if err := insert(ctx, p.tx, &m); err != nil {
		return err
	}
	file.memoryID = m.ID
	if err := saveFile(ctx, p.tx, path, file); err != nil {
		return err
	}
	p.report.Added++
	if p.bulk {
		p.batch.Hash[m.ID] = m.hash()
		return nil
	}
	_, err = event.Record(ctx, p.tx, event.Event{Kind: event.Add, MemoryID: m.ID, Actor: "claude", After: m.snapshot().json()})
	return err
}

// changed handles a file that isn't what it was. Once memrc has taken over, a
// memory that was edited here keeps that edit.
func (p *pull) changed(ctx context.Context, path string, old, file seenFile, m Memory) error {
	if file.hash != old.hash {
		ours, err := byRef(ctx, p.tx, old.memoryID)
		if err != nil {
			return err
		}
		if !p.seen.takenOver || ours.said() == old.hash {
			next := ours
			next.Title, next.Summary, next.Body, next.Kind = m.Title, m.Summary, m.Body, m.Kind
			if err := p.reword(ctx, ours, next, path); err != nil {
				return err
			}
		}
	}
	return saveFile(ctx, p.tx, path, file)
}

func (p *pull) reword(ctx context.Context, ours, next Memory, path string) error {
	if ours.State != Archived {
		if _, err := twin(ctx, p.tx, next); err == nil {
			p.report.Repeats = append(p.report.Repeats, path)
			return nil
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	p.report.Updated++
	_, err := put(ctx, p.tx, ours, &next, event.Event{Kind: event.Update, Actor: "claude"})
	return err
}

// missing archives memories whose files are gone. Losing most of a folder at
// once is more likely an accident than a cleanup, so then it only reports.
func (p *pull) missing(ctx context.Context, f claudefs.Folder) error {
	if p.seen.takenOver {
		return nil
	}
	had, gone := p.seen.under(f)
	if len(gone) >= 3 && len(gone)*2 > had {
		p.report.Vanished = append(p.report.Vanished, f.Dir)
		return nil
	}
	for _, path := range gone {
		m, err := byRef(ctx, p.tx, p.seen.files[path].memoryID)
		if err != nil {
			return err
		}
		if err := forgetFile(ctx, p.tx, path); err != nil {
			return err
		}
		if m.State == Archived {
			continue
		}
		next := m
		next.State = Archived
		if _, err := put(ctx, p.tx, m, &next, event.Event{Kind: event.Archive, Actor: "claude"}); err != nil {
			return err
		}
		p.report.Archived++
	}
	return nil
}

func (p *pull) project(ctx context.Context, f claudefs.Folder) (string, error) {
	if id, ok := p.projects[f.Name]; ok {
		return id, nil
	}
	found, err := project.ForClaude(ctx, p.tx, f.Name, f.Roots())
	if err != nil {
		return "", err
	}
	p.projects[f.Name] = found.ID
	return found.ID, nil
}

// said covers everything Claude can change about a memory.
func (m Memory) said() string { return digest(m.Kind, m.Title, m.Summary, m.Body) }

func fromDoc(d claudefs.Doc, title string, stamp claudefs.Stamp) Memory {
	for _, t := range []string{d.Description, d.Name} {
		if title == "" {
			title = t
		}
	}
	at := d.Modified.UnixMilli()
	if d.Modified.IsZero() {
		at = stamp.MTime / int64(time.Millisecond)
	}
	m := Memory{
		ID: uuid.Must(uuid.NewV7()).String(), Kind: d.Kind, Title: text.Clip(text.OneLine(title), MaxTitle),
		Summary: text.OneLine(d.Description), Body: d.Body, State: Live,
		Agent: "claude", Thread: d.Thread, CreatedAt: at, UpdatedAt: at,
	}
	if !validKind(m.Kind) {
		m.Kind = "project"
	}
	return m
}
