// Package memory keeps what agents have learned.
package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/text"
)

// States a memory can be in.
const (
	Live     = "live"     // offered when a session starts
	Demand   = "demand"   // only found by searching
	Archived = "archived" // put away
)

// GlobalBudget is how many tokens of global memory a session starts with.
// Pinned ones have to fit in it.
const GlobalBudget = 1500

// SessionLiveLimit is how many non-feedback memories one agent session may put
// into every future startup list before further saves become search-only.
const SessionLiveLimit = 5

// MaxTitle is the longest a title may be, in characters.
const MaxTitle = 80

var (
	// ErrNotFound means there's no such memory.
	ErrNotFound = errors.New("no such memory")
	// ErrLooksSecret means the text seems to contain a key.
	ErrLooksSecret = errors.New("this looks like it contains a key, so it wasn't saved. If it doesn't, add --not-secret")
	// ErrNoProject means we aren't in a project and nobody asked for global.
	ErrNoProject = errors.New("this folder isn't a project; add --global to save it for everywhere")
	// ErrClaudeOwned means the memory is a copy of one Claude still manages.
	ErrClaudeOwned = errors.New("Claude manages this one until memrc takes over; change it there or save a new one")
	// ErrChanged means it isn't what the caller last saw.
	ErrChanged = errors.New("this changed while you were looking")
	// ErrChangedLater means a later change is in the way of an undo.
	ErrChangedLater = errors.New("it changed again after that; undo the later change first")
	// ErrAlreadyUndone means that change has been undone before.
	ErrAlreadyUndone = errors.New("already undone")
	// ErrCantUndo means there's nothing to go back to.
	ErrCantUndo = errors.New("that can't be undone")
	// ErrDuplicate means another memory already says exactly this.
	ErrDuplicate = errors.New("there's already one exactly like it")
	// ErrPinProject means it's not a global memory.
	ErrPinProject = errors.New("only global memories can be pinned")
	// ErrPinFull means the pinned ones already fill the space there is.
	ErrPinFull = errors.New("too many are pinned already; unpin one first")
	// ErrNotSaved means we're somewhere that can't be written to.
	ErrNotSaved = errors.New("NOT saved: this sandbox can't write anywhere memrc can pick it up")
)

// Memory is one thing worth remembering. ProjectID is empty for a global one.
type Memory struct {
	ID        string
	Num       int64
	ProjectID string
	Kind      string
	Title     string
	Summary   string
	Body      string
	Quote     string
	State     string
	Pinned    bool
	Agent     string
	Thread    string
	Uses      int64
	UsedAt    int64
	CreatedAt int64
	UpdatedAt int64
}

// Ref is the short name people and agents use, like m12.
func (m Memory) Ref() string { return fmt.Sprintf("m%d", m.Num) }

// Brief is the memory in one line, as sessions see global ones.
func (m Memory) Brief() string {
	s := m.Ref() + " " + m.Title
	if m.Summary != "" && m.Summary != m.Title {
		s += ": " + text.Clip(m.Summary, 60)
	}
	return s
}

// Rev changes whenever the memory does.
func (m Memory) Rev() string { return short(m.snapshot().json()) }

// hash is the same for two memories that say the same thing.
func (m Memory) hash() string { return digest(m.Title, m.Body) }

// snapshot is the part of a memory that undo restores. How often it was read
// isn't a change.
type snapshot struct {
	ProjectID string `json:"project,omitempty"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	Body      string `json:"body,omitempty"`
	Quote     string `json:"quote,omitempty"`
	State     string `json:"state"`
	Pinned    bool   `json:"pinned,omitempty"`
}

func (m Memory) snapshot() snapshot {
	return snapshot{m.ProjectID, m.Kind, m.Title, m.Summary, m.Body, m.Quote, m.State, m.Pinned}
}

func (m *Memory) apply(s snapshot) {
	m.ProjectID, m.Kind, m.Title, m.Summary = s.ProjectID, s.Kind, s.Title, s.Summary
	m.Body, m.Quote, m.State, m.Pinned = s.Body, s.Quote, s.State, s.Pinned
}

// sameText is true when only where it's kept differs, not what it says.
func (s snapshot) sameText(o snapshot) bool {
	s.ProjectID, s.State, s.Pinned = o.ProjectID, o.State, o.Pinned
	return s == o
}

func (s snapshot) json() string {
	b, _ := json.Marshal(s) // plain strings can't fail
	return string(b)
}

func digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func short(s string) string { return digest(s)[:16] }

// Draft is a memory someone wants to save.
type Draft struct {
	ProjectID string // where it belongs, unless Global
	Global    bool
	Dir       string // the folder it was saved from
	Kind      string
	Title     string
	Summary   string
	Body      string
	Quote     string
	Agent     string
	Thread    string
	Team      string // who else it's for: ForProject, ForTeam, or nobody
}

// Who else a memory can be for.
const (
	ForProject = "project" // colleagues who work on the same project
	ForTeam    = "team"    // all of them
)

// tidy cleans a draft up and says what's wrong with it, if anything.
func (d *Draft) tidy(notSecret bool) error {
	d.Title, d.Summary = text.OneLine(d.Title), text.OneLine(d.Summary)
	d.Body, d.Quote = strings.TrimSpace(d.Body), strings.TrimSpace(d.Quote)
	if d.Title == "" {
		return errors.New("a memory needs a title")
	}
	if n := len([]rune(d.Title)); n > MaxTitle {
		return fmt.Errorf("the title is %d characters; keep it to %d and put the rest in --body", n, MaxTitle)
	}
	if d.Kind != "" && !validKind(d.Kind) {
		return fmt.Errorf("unknown kind %q; use feedback, project, reference or user", d.Kind)
	}
	if !notSecret && text.HasKey(strings.Join([]string{d.Title, d.Summary, d.Body, d.Quote}, "\n")) {
		return ErrLooksSecret
	}
	return nil
}

// memory is what saving the draft would make.
func (d Draft) memory() Memory {
	now := time.Now().UnixMilli()
	m := Memory{
		ID: uuid.Must(uuid.NewV7()).String(), Kind: d.Kind, Title: d.Title, Summary: d.Summary, Body: d.Body, Quote: d.Quote,
		State: Live, Agent: d.Agent, Thread: d.Thread, CreatedAt: now, UpdatedAt: now,
	}
	if !d.Global {
		m.ProjectID = d.ProjectID
	}
	if m.Kind == "" {
		m.Kind = "project"
	}
	return m
}

func validKind(k string) bool {
	switch k {
	case "feedback", "project", "reference", "user":
		return true
	}
	return false
}

// AddMode says what to do when something similar is already saved.
type AddMode struct {
	Update    string // change this one instead
	ForceNew  bool   // save another one anyway
	NotSecret bool   // it looks like a key but isn't
}

// Results of adding.
const (
	Created = "created"
	Updated = "updated"
	Same    = "same"    // already had it
	Similar = "similar" // not saved; the caller should decide
	Queued  = "queued"  // saved from a sandbox, stored later
)

// AddResult is what happened.
type AddResult struct {
	Status       string
	Memory       Memory
	Similar      []Memory
	EventID      int64
	SessionCount int
}

// Filter narrows a list. An empty one lists everything that isn't archived.
type Filter struct {
	ProjectID string // this project and global
	Only      bool   // this project without global
	Global    bool   // only global
	Archived  bool   // archived ones instead
	Personal  bool   // only those no team shares
	Skip      int    // leave out the first so many
	Limit     int    // at most this many; 0 is all
}
