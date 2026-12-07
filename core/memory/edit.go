package memory

import (
	"context"
	"database/sql"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

// Edit changes the words of a memory. rev is the Rev the caller last saw; if
// someone changed it since, nothing is written.
func (s *Service) Edit(ctx context.Context, ref, rev, title, body, who string) (int64, error) {
	d := Draft{Title: title, Body: body}
	if err := d.tidy(false); err != nil {
		return 0, err
	}
	return s.edit(ctx, ref, event.Event{Kind: event.Update, Actor: who}, func(m *Memory) error {
		if m.Rev() != rev {
			return ErrChanged
		}
		m.Title, m.Body = d.Title, d.Body
		return nil
	})
}

// Archive puts a memory away.
func (s *Service) Archive(ctx context.Context, ref, who string) (int64, error) {
	if s.db.ReadOnly() {
		return 0, s.queueArchive(ctx, ref, who)
	}
	return s.edit(ctx, ref, event.Event{Kind: event.Archive, Actor: who}, func(m *Memory) error {
		m.State = Archived
		return nil
	})
}

// Restore brings an archived memory back.
func (s *Service) Restore(ctx context.Context, ref, who string) (int64, error) {
	return s.edit(ctx, ref, event.Event{Kind: event.Restore, Actor: who}, func(m *Memory) error {
		m.State = Live
		return nil
	})
}

// SetScope moves a memory to a project, or makes it global when projectID is
// empty.
func (s *Service) SetScope(ctx context.Context, ref, projectID, who string) (int64, error) {
	return s.edit(ctx, ref, event.Event{Kind: event.Scope, Actor: who}, func(m *Memory) error {
		m.ProjectID = projectID
		if projectID != "" {
			m.Pinned = false
		}
		return nil
	})
}

// Pin keeps a global memory in view at the start of every session.
func (s *Service) Pin(ctx context.Context, ref string, on bool, who string) (id int64, err error) {
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		m, err := byRef(ctx, tx, ref)
		if err != nil || m.Pinned == on {
			return err
		}
		if on {
			if err := canPin(ctx, tx, m); err != nil {
				return err
			}
		}
		next := m
		next.Pinned = on
		id, err = replace(ctx, tx, m, &next, event.Event{Kind: event.Pin, Actor: who})
		return err
	})
	return id, err
}

func canPin(ctx context.Context, q db.Q, m Memory) error {
	if m.ProjectID != "" {
		return ErrPinProject
	}
	pinned, err := many(ctx, q, `WHERE pinned = 1 AND project_id IS NULL AND state <> 'archived'`)
	if err != nil {
		return err
	}
	used := text.Estimate(m.Brief())
	for _, p := range pinned {
		used += text.Estimate(p.Brief()) + 1
	}
	if used > GlobalBudget {
		return ErrPinFull
	}
	return nil
}

// edit applies fn to a memory. It returns the event number, or 0 when fn
// changed nothing.
func (s *Service) edit(ctx context.Context, ref string, e event.Event, fn func(*Memory) error) (id int64, err error) {
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		m, err := byRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		next := m
		if err := fn(&next); err != nil {
			return err
		}
		if next.snapshot() == m.snapshot() {
			return nil
		}
		id, err = replace(ctx, tx, m, &next, e)
		return err
	})
	return id, err
}
