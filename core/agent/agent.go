// Package agent lets memrc take over an AI's memory, and give it back.
package agent

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/confedit"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/run"
)

// States an agent can be in.
const (
	Missing = "missing" // not on this computer
	Off     = "off"     // uses its own memory
	Waiting = "waiting" // set up, but the user has to approve the hooks
	On      = "on"      // uses memrc
	Error   = "error"   // set up, but something isn't right
)

var (
	// ErrUnknown means there's no agent by that name.
	ErrUnknown = errors.New("memrc doesn't know that agent; try codex, claude or gemini")
	// ErrMissing means the agent isn't installed.
	ErrMissing = errors.New("can't find it on this computer")
	// ErrNotSetUp means memrc's own program isn't where hooks will look for it.
	ErrNotSetUp = errors.New("run memrc setup first")
	// ErrChanged means a file isn't what it was when the plan was made.
	ErrChanged = confedit.ErrChanged
)

// Agent is an AI memrc can take over.
type Agent interface {
	ID() string
	Name() string
	// Dirs lists where it keeps its settings. None means it isn't installed.
	Dirs(ctx context.Context) ([]string, error)
	// edits is what taking over changes in one of those folders.
	edits(dir, program string) []edit
}

// Service takes agents over.
type Service struct {
	db       *db.DB
	home     string
	memories *memory.Service
	projects *project.Service
	agents   []Agent
}

// New makes a Service. home is memrc's own folder.
func New(d *db.DB, home string, m *memory.Service, p *project.Service) *Service {
	return &Service{d, home, m, p, []Agent{claude{m}, codex{}, gemini{}}}
}

// Program is the copy of memrc that hooks run.
func (s *Service) Program() string { return filepath.Join(s.home, "bin", run.Exe("memrc")) }

func (s *Service) find(id string) (Agent, error) {
	for _, a := range s.agents {
		if a.ID() == id {
			return a, nil
		}
	}
	return nil, ErrUnknown
}

// Status is how an agent is doing.
type Status struct {
	ID, Name, State string
}

// List says how every agent is doing. It only reads a few files, so it's quick;
// Check looks harder.
func (s *Service) List(ctx context.Context) ([]Status, error) {
	var out []Status
	for _, a := range s.agents {
		st, err := s.status(ctx, a)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

func (s *Service) status(ctx context.Context, a Agent) (Status, error) {
	st := Status{ID: a.ID(), Name: a.Name()}
	var err error
	if st.State, err = state(ctx, s.db.Read(), a.ID()); err != nil {
		return st, err
	}
	dirs, err := a.Dirs(ctx)
	if err != nil {
		return st, err
	}
	switch {
	case st.State == Off && len(dirs) == 0:
		st.State = Missing
	case st.State == On || st.State == Waiting:
		// Some tools rewrite the whole settings file, and our part goes with it.
		ok, err := s.inPlace(ctx, a.ID())
		if err != nil {
			return st, err
		}
		if !ok {
			st.State = Error
		}
	}
	return st, nil
}
