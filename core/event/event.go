// Package event is the history of what changed, which undo relies on.
package event

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zriyox/memrc/internal/db"
)

// Kinds of events.
const (
	Add     = "add"
	Update  = "update"
	Archive = "archive"
	Restore = "restore"
	Scope   = "scope"
	Pin     = "pin"
	Import  = "import"
	Undo    = "undo"
)

// ErrNotFound means there's no event with that number.
var ErrNotFound = errors.New("no such change")

// Event is one change. Before and After are JSON, and empty when there was
// nothing before or after.
type Event struct {
	ID, At        int64
	Kind, Actor   string
	MemoryID      string
	Before, After string
	Note          string
	UndoOf        int64 // the event this one undid
	UndoneBy      int64 // the event that undid this one
}

// Service reads the history.
type Service struct{ db *db.DB }

// New makes a Service.
func New(d *db.DB) *Service { return &Service{db: d} }

// Record adds an event inside the caller's transaction and returns its number.
func Record(ctx context.Context, tx *sql.Tx, e Event) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO event (at, kind, memory_id, actor, before, after, note, undo_of) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		time.Now().UnixMilli(), e.Kind, orNull(e.MemoryID), e.Actor, orNull(e.Before), orNull(e.After), orNull(e.Note),
		sql.NullInt64{Int64: e.UndoOf, Valid: e.UndoOf != 0})
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

const columns = `SELECT e.id, e.at, e.kind, ifnull(e.memory_id, ''), e.actor, ifnull(e.before, ''), ifnull(e.after, ''),
	ifnull(e.note, ''), ifnull(e.undo_of, 0), ifnull(u.id, 0)
	FROM event e LEFT JOIN event u ON u.undo_of = e.id `

func scan(row interface{ Scan(...any) error }) (e Event, err error) {
	err = row.Scan(&e.ID, &e.At, &e.Kind, &e.MemoryID, &e.Actor, &e.Before, &e.After, &e.Note, &e.UndoOf, &e.UndoneBy)
	return e, err
}

// Get returns one event.
func Get(ctx context.Context, q db.Q, id int64) (Event, error) {
	e, err := scan(q.QueryRowContext(ctx, columns+`WHERE e.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	return e, db.Explain(err)
}

// List returns the newest events first.
func (s *Service) List(ctx context.Context, limit int) ([]Event, error) {
	rows, err := s.db.Read().QueryContext(ctx, columns+`ORDER BY e.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []Event
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// Page returns events older than before, newest first, without the undos
// themselves. Zero starts at the newest.
func (s *Service) Page(ctx context.Context, before int64, limit int) ([]Event, error) {
	rows, err := s.db.Read().QueryContext(ctx, columns+`WHERE e.kind <> 'undo' AND (?1 = 0 OR e.id < ?1) ORDER BY e.id DESC LIMIT ?2`, before, limit)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []Event
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// Last follows an event through every undo and redo. undone says whether the
// event is currently undone, and last is the one to undo next.
func (s *Service) Last(ctx context.Context, e Event) (last Event, undone bool, err error) {
	for e.UndoneBy != 0 {
		if e, err = Get(ctx, s.db.Read(), e.UndoneBy); err != nil {
			return e, false, err
		}
		undone = !undone
	}
	return e, undone, nil
}

func orNull(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
