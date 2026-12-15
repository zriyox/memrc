package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
)

// note is something waiting to be done: a memory to store, one to put away, or
// some that were read.
type note struct {
	Draft   Draft    `json:"draft"`
	Mode    AddMode  `json:"mode"`
	Archive string   `json:"archive,omitempty"` // an ID
	Who     string   `json:"who,omitempty"`
	Used    []string `json:"used,omitempty"` // IDs
	Where   string   `json:"where,omitempty"`
}

// queue saves a memory from somewhere the database can't be written. The same
// questions get asked here as anywhere, because there's nobody to ask later.
func (s *Service) queue(ctx context.Context, d Draft, mode AddMode) (AddResult, error) {
	q := s.db.Read()
	if mode.Update != "" {
		m, err := byRef(ctx, q, mode.Update)
		if err != nil {
			return AddResult{}, err
		}
		managed, err := claudeManages(ctx, q, m.ID)
		if err != nil {
			return AddResult{}, err
		}
		if managed {
			return AddResult{}, ErrClaudeOwned
		}
		mode.Update = m.ID
	} else {
		ready, out, err := check(ctx, q, d.memory(), mode.ForceNew)
		if err != nil || !ready {
			return out, err
		}
		mode.ForceNew = true
	}
	if err := leave(note{Draft: d, Mode: mode}); err != nil {
		return AddResult{}, err
	}
	return AddResult{Status: Queued}, nil
}

// queueArchive is the same for putting a memory away.
func (s *Service) queueArchive(ctx context.Context, ref, who string) error {
	m, err := byRef(ctx, s.db.Read(), ref)
	if err != nil {
		return err
	}
	return leave(note{Archive: m.ID, Who: who})
}

func leave(n note) error {
	body, err := json.Marshal(n)
	if err != nil {
		return err
	}
	if err := inbox.Put(home.Inbox(), body); err != nil {
		return fmt.Errorf("%w (%v)", ErrNotSaved, err)
	}
	return nil
}

// Take stores one memory that was saved from a sandbox.
func (s *Service) Take(ctx context.Context, body []byte) error {
	var w note
	if json.Unmarshal(body, &w) != nil {
		return inbox.Bad
	}
	err := s.collect(ctx, w)
	if err == nil || errors.Is(err, db.ErrBusy) || ctx.Err() != nil {
		return err
	}
	return fmt.Errorf("%w: %v", inbox.Bad, err)
}

func (s *Service) collect(ctx context.Context, w note) error {
	if len(w.Used) > 0 {
		return s.MarkUsed(ctx, w.Used, Reader{w.Who, w.Where})
	}
	if w.Archive != "" {
		_, err := s.Archive(ctx, w.Archive, w.Who)
		return err
	}
	if !w.Draft.Global && w.Mode.Update == "" {
		p, err := project.New(s.db).Resolve(ctx, w.Draft.Dir)
		if err != nil {
			return err
		}
		if p == nil {
			return ErrNoProject
		}
		w.Draft.ProjectID = p.ID
	}
	r, err := s.add(ctx, w.Draft, w.Mode, true)
	if err == nil && w.Draft.Team != "" && r.Memory.ID != "" && s.Share != nil {
		s.Share(ctx, w.Draft, r.Memory)
	}
	if w.Mode.Update != "" && errors.Is(err, ErrClaudeOwned) {
		return s.collect(ctx, note{Draft: w.Draft, Mode: AddMode{ForceNew: true, NotSecret: w.Mode.NotSecret}})
	}
	return err
}
