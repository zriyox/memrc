package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/zriyox/memrc/core/event"
)

// Undo takes one change back, and returns the number of the event that did so.
// Undoing that event brings the change back again.
//
// It only works while the memory still is what the change made it. Anything
// else would silently throw away a later edit.
func (s *Service) Undo(ctx context.Context, id int64, who string) (done int64, err error) {
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		e, err := event.Get(ctx, tx, id)
		if err != nil {
			return err
		}
		if e.UndoneBy != 0 {
			return fmt.Errorf("%w by change %d; undo that one to bring it back", ErrAlreadyUndone, e.UndoneBy)
		}
		if e.MemoryID == "" {
			done, err = undoBatch(ctx, tx, e, who)
		} else {
			done, err = undoOne(ctx, tx, e, who)
		}
		return err
	})
	return done, err
}

// Undoable says whether nothing is in the way of undoing an event.
func (s *Service) Undoable(ctx context.Context, e event.Event) (bool, error) {
	if e.After == "" {
		return false, nil
	}
	if e.MemoryID == "" {
		return true, nil
	}
	m, err := byRef(ctx, s.db.Read(), e.MemoryID)
	return err == nil && m.snapshot().json() == e.After, err
}

func undoOne(ctx context.Context, tx *sql.Tx, e event.Event, who string) (int64, error) {
	m, err := byRef(ctx, tx, e.MemoryID)
	if err != nil {
		return 0, err
	}
	if e.After == "" || m.snapshot().json() != e.After {
		return 0, ErrChangedLater
	}
	next := m
	if e.Before == "" {
		next.State = Archived
	} else {
		var before snapshot
		if err := json.Unmarshal([]byte(e.Before), &before); err != nil {
			return 0, fmt.Errorf("read change %d: %w", e.ID, err)
		}
		next.apply(before)
	}
	return replace(ctx, tx, m, &next, event.Event{Kind: event.Undo, Actor: who, UndoOf: e.ID})
}

// batch is what an import, or undoing one, stores about the memories it touched.
// Hash is what each said at the time.
type batch struct {
	State string            `json:"state"` // the state it left them in
	Hash  map[string]string `json:"memories"`
}

func (b batch) json() string {
	s, _ := json.Marshal(b) // plain strings can't fail
	return string(s)
}

// undoBatch moves everything an import brought in to the archive, or back out.
// Memories that were edited or moved since are left alone.
func undoBatch(ctx context.Context, tx *sql.Tx, e event.Event, who string) (int64, error) {
	var was batch
	if e.After == "" || json.Unmarshal([]byte(e.After), &was) != nil || len(was.Hash) == 0 {
		return 0, ErrCantUndo
	}
	now := batch{State: Archived, Hash: map[string]string{}}
	if was.State == Archived {
		now.State = Live
	}
	for id, hash := range was.Hash {
		m, err := byRef(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if m.hash() != hash || m.State != was.State {
			continue
		}
		if now.State == Live {
			if _, err := twin(ctx, tx, m); err == nil {
				continue // someone saved it again meanwhile
			}
		}
		m.State = now.State
		if err := save(ctx, tx, m); err != nil {
			return 0, err
		}
		now.Hash[id] = hash
	}
	note := fmt.Sprintf("%d", len(now.Hash))
	if left := len(was.Hash) - len(now.Hash); left > 0 {
		note += fmt.Sprintf(", left %d that changed since", left)
	}
	return event.Record(ctx, tx, event.Event{Kind: event.Undo, Actor: who, Note: note, After: now.json(), UndoOf: e.ID})
}
