package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

// similarEnough is how much two memories must overlap before we ask whether
// they're the same thing. Word overlap alone is a poor judge, so the bar is low
// and the agent decides.
const similarEnough = 0.25

const MaxBody = 3000

// Service saves, finds and changes memories.
type Service struct {
	db *db.DB
	// Share is called with what was saved from a sandbox for the team.
	Share func(ctx context.Context, d Draft, m Memory)
}

// New makes a Service.
func New(d *db.DB) *Service { return &Service{db: d} }

// Add saves a memory, unless it's already there or looks like one that is.
func (s *Service) Add(ctx context.Context, d Draft, mode AddMode) (AddResult, error) {
	return s.add(ctx, d, mode, false)
}

func (s *Service) add(ctx context.Context, d Draft, mode AddMode, alreadyQueued bool) (AddResult, error) {
	if err := d.tidy(mode.NotSecret); err != nil {
		return AddResult{}, err
	}
	if !alreadyQueued {
		if size := utf8.RuneCountInString(d.Body); size > MaxBody {
			return AddResult{}, fmt.Errorf("the body is %d characters; split it into memories of at most %d characters each", size, MaxBody)
		}
	}
	if s.db.ReadOnly() {
		return s.queue(ctx, d, mode)
	}
	if d.ProjectID == "" && !d.Global && mode.Update == "" {
		return AddResult{}, ErrNoProject
	}
	var out AddResult
	err := s.db.Tx(ctx, func(tx *sql.Tx) (err error) {
		if mode.Update != "" {
			out, err = change(ctx, tx, mode.Update, d)
		} else {
			out, err = create(ctx, tx, d, mode.ForceNew)
		}
		return err
	})
	return out, err
}

func create(ctx context.Context, tx *sql.Tx, d Draft, forceNew bool) (AddResult, error) {
	m := d.memory()
	ready, out, err := check(ctx, tx, m, forceNew)
	if err != nil || !ready {
		return out, err
	}
	if err := insert(ctx, tx, &m); err != nil {
		return AddResult{}, err
	}
	id, err := event.Record(ctx, tx, event.Event{Kind: event.Add, MemoryID: m.ID, Actor: actor(d.Agent), After: m.snapshot().json()})
	return AddResult{Status: Created, Memory: m, EventID: id}, err
}

// check says whether m is ready to be saved. If not, the result says why.
func check(ctx context.Context, q db.Q, m Memory, forceNew bool) (ready bool, out AddResult, err error) {
	for _, place := range []string{m.ProjectID, ""} {
		there := m
		there.ProjectID = place
		if have, err := twin(ctx, q, there); err == nil {
			return false, AddResult{Status: Same, Memory: have}, nil
		} else if !errors.Is(err, ErrNotFound) {
			return false, AddResult{}, err
		}
	}
	if forceNew {
		return true, AddResult{}, nil
	}
	similar, err := lookAlikes(ctx, q, m)
	return err == nil && len(similar) == 0, AddResult{Status: Similar, Similar: similar}, err
}

// change applies a draft to an existing memory. Anything the draft leaves out
// stays as it was.
func change(ctx context.Context, tx *sql.Tx, ref string, d Draft) (AddResult, error) {
	m, err := byRef(ctx, tx, ref)
	if err != nil {
		return AddResult{}, err
	}
	next := m
	next.Title = d.Title
	for _, f := range []struct{ to, from *string }{
		{&next.Kind, &d.Kind}, {&next.Summary, &d.Summary}, {&next.Body, &d.Body}, {&next.Quote, &d.Quote},
	} {
		if *f.from != "" {
			*f.to = *f.from
		}
	}
	if next.State == Archived {
		next.State = Live
	}
	if next.snapshot() == m.snapshot() {
		return AddResult{Status: Same, Memory: m}, nil
	}
	id, err := replace(ctx, tx, m, &next, event.Event{Kind: event.Update, Actor: actor(d.Agent)})
	return AddResult{Status: Updated, Memory: next, EventID: id}, err
}

// replace is put, for changes that don't come from Claude. Until memrc takes
// over, Claude's copy wins, so rewording ours would only be lost.
func replace(ctx context.Context, tx *sql.Tx, old Memory, next *Memory, e event.Event) (int64, error) {
	if !next.snapshot().sameText(old.snapshot()) {
		managed, err := claudeManages(ctx, tx, old.ID)
		if err != nil {
			return 0, err
		}
		if managed {
			return 0, ErrClaudeOwned
		}
	}
	return put(ctx, tx, old, next, e)
}

// put stores next over old and records the change.
func put(ctx context.Context, tx *sql.Tx, old Memory, next *Memory, e event.Event) (int64, error) {
	// Always later than before, or a change right after another would look like none.
	next.UpdatedAt = max(time.Now().UnixMilli(), old.UpdatedAt+1)
	if err := save(ctx, tx, *next); err != nil {
		return 0, duplicate(err)
	}
	e.MemoryID, e.Before, e.After = old.ID, old.snapshot().json(), next.snapshot().json()
	return event.Record(ctx, tx, e)
}

func duplicate(err error) error {
	if db.IsDuplicate(err) {
		return ErrDuplicate
	}
	return err
}

// lookAlikes returns up to five existing memories that might be the same thing.
func lookAlikes(ctx context.Context, q db.Q, m Memory) ([]Memory, error) {
	near, err := neighbours(ctx, q, m.ProjectID)
	if err != nil {
		return nil, err
	}
	score := map[string]float64{}
	var hits []Memory
	for _, n := range near {
		s := max(text.Overlap(m.Title, n.Title), text.Overlap(m.Title+" "+m.Summary, n.Title+" "+n.Summary))
		if s >= similarEnough {
			score[n.ID] = s
			hits = append(hits, n)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return score[hits[i].ID] > score[hits[j].ID] })
	return hits[:min(len(hits), 5)], nil
}

// Get returns one memory, by "m12" or by ID.
func (s *Service) Get(ctx context.Context, ref string) (Memory, error) {
	return byRef(ctx, s.db.Read(), ref)
}

// List returns memories, the most recently changed first.
func (s *Service) List(ctx context.Context, f Filter) ([]Memory, error) {
	return list(ctx, s.db.Read(), f)
}

// Stats sums up what there is.
func (s *Service) Stats(ctx context.Context) (Stats, error) { return stats(ctx, s.db.Read()) }

// CountByProject says how many memories each project has, or only those no team
// shares. Global ones are under an empty ID.
func (s *Service) CountByProject(ctx context.Context, personal bool) (map[string]int, error) {
	return countByProject(ctx, s.db.Read(), personal)
}

// ClaudeManages is true while Claude's own copy of a memory is the one that
// counts, so ours can't be reworded.
func (s *Service) ClaudeManages(ctx context.Context, id string) (bool, error) {
	return claudeManages(ctx, s.db.Read(), id)
}

// CameFrom is the project a global memory was in before, empty if none.
func (s *Service) CameFrom(ctx context.Context, id string) (string, error) {
	return cameFrom(ctx, s.db.Read(), id)
}

// MarkUsed notes that these were read. From a sandbox it's noted later, and it's
// no reason to fail if it can't be.
func (s *Service) MarkUsed(ctx context.Context, ids []string, by Reader) error {
	if len(ids) == 0 {
		return nil
	}
	if s.db.ReadOnly() {
		leave(note{Used: ids, Who: by.Agent, Where: by.Project})
		return nil
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error { return markUsed(ctx, tx, ids, by) })
}

// Reader is who read a memory, and in which project.
type Reader struct{ Agent, Project string }

// Use is a memory that was read.
type Use struct {
	MemoryID, Title, Agent, Project string
	Times, At                       int64
}

// Uses lists what was read lately, newest first.
func (s *Service) Uses(ctx context.Context, limit int) ([]Use, error) {
	return uses(ctx, s.db.Read(), limit)
}

func actor(agent string) string {
	if agent == "" {
		return "you"
	}
	return agent
}
