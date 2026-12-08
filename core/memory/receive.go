package memory

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zriyox/memrc/core/event"
)

// Received is a memory as it is on a team's server.
type Received struct {
	ID        string // ours if we have it, or the one to give it
	ProjectID string
	Title     string
	Summary   string
	Body      string
	Quote     string
	Kind      string
	Agent     string
	Gone      bool
	Who       string // who to put in the history
}

// Receive makes our copy say what the team's does, in the caller's transaction.
// It returns the ID of our copy, empty if there was never any need for one.
func Receive(ctx context.Context, tx *sql.Tx, in Received) (string, error) {
	old, err := byRef(ctx, tx, in.ID)
	if errors.Is(err, ErrNotFound) {
		if in.Gone {
			return "", nil
		}
		return receiveNew(ctx, tx, in)
	}
	if err != nil {
		return "", err
	}
	next, e := old, event.Event{Kind: event.Update, Actor: in.Who}
	switch {
	case in.Gone:
		next.State, e.Kind = Archived, event.Archive
	case old.State == Archived:
		next.State, e.Kind = Live, event.Restore
	}
	if !in.Gone {
		next.Title, next.Summary, next.Body, next.Quote, next.Kind = in.Title, in.Summary, in.Body, in.Quote, in.Kind
	}
	if next.snapshot() == old.snapshot() {
		return old.ID, nil
	}
	if _, err := twin(ctx, tx, next); next.State != Archived && !errors.Is(err, ErrNotFound) {
		return old.ID, err // we have one just like it, so this one can stay as it was
	}
	_, err = put(ctx, tx, old, &next, e)
	return old.ID, err
}

func receiveNew(ctx context.Context, tx *sql.Tx, in Received) (string, error) {
	now := time.Now().UnixMilli()
	m := Memory{ID: in.ID, ProjectID: in.ProjectID, Kind: in.Kind, Title: in.Title, Summary: in.Summary, Body: in.Body, Quote: in.Quote,
		State: Live, Agent: in.Agent, CreatedAt: now, UpdatedAt: now}
	if have, err := twin(ctx, tx, m); !errors.Is(err, ErrNotFound) {
		return have.ID, err // the same thing, so it becomes one
	}
	if err := insert(ctx, tx, &m); err != nil {
		return "", err
	}
	_, err := event.Record(ctx, tx, event.Event{Kind: event.Add, MemoryID: m.ID, Actor: in.Who, After: m.snapshot().json()})
	return m.ID, err
}

// PutAway archives a memory in the caller's transaction, if it isn't already.
func PutAway(ctx context.Context, tx *sql.Tx, id, who string) error {
	old, err := byRef(ctx, tx, id)
	if err != nil || old.State == Archived {
		return err
	}
	next := old
	next.State = Archived
	_, err = put(ctx, tx, old, &next, event.Event{Kind: event.Archive, Actor: who})
	return err
}

// InTx reads one memory in the caller's transaction.
func InTx(ctx context.Context, tx *sql.Tx, ref string) (Memory, error) { return byRef(ctx, tx, ref) }
