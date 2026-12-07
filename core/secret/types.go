// Package secret keeps the keys people hand to their agents, and remembers what
// each was used for. Nothing in here returns a key's value; Lend lets one be
// looked at, for the copy button.
package secret

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/zriyox/memrc/internal/text"
)

var (
	// ErrNotFound means there's no key by that name.
	ErrNotFound = errors.New("no key by that name; memrc secret list shows them")
	// ErrNoParam means the key doesn't have that parameter.
	ErrNoParam = errors.New("it has no parameter by that name")
	// ErrNoGuess means that k-number is gone or never was.
	ErrNoGuess = errors.New("that one is gone; ask the user to paste it again")
	// ErrNoNote means nobody said what it's for.
	ErrNoNote = errors.New(`say what it's for with --note "…"`)
	// ErrInNote means the note gives the key away.
	ErrInNote = errors.New("the note contains the key itself; say what it's for instead")
	// ErrExposed means a key was about to be put on a command line.
	ErrExposed = errors.New("that looks like a key. Don't put it on the command line: use @k1, or - to read it from standard input")
	// ErrShared means other keys have the same value, so someone has to decide.
	ErrShared = errors.New("other keys have the same value")
	// ErrTaken means the name is in use.
	ErrTaken = errors.New("there's already a key by that name")
	// ErrNoOld means there's nothing to go back to.
	ErrNoOld = errors.New("there's no earlier value to go back to")
	// ErrUntraced means using the key would leave no trace.
	ErrUntraced = errors.New("this sandbox can't write down what the key is used for, so it can't be used here")
)

// Unknown is the parameter name when nobody knows it.
const Unknown = "value"

// MaxNote is the longest a note may be, in characters.
const MaxNote = 80

// Secret is one service's keys.
type Secret struct {
	ID, Name  string
	Rev       int64
	Params    []Param
	Agents    []string // who has used the current value
	LastAt    int64    // when it was last used, 0 for never
	LastNote  string   // what for
	Projects  []string // where
	CreatedAt int64
	CanRevert []string // parameters that can go back to an earlier value
}

// Param is one of its parameters. Plain is empty for a secret one.
type Param struct {
	Name   string
	Secret bool
	Plain  string
	Shared []string // other keys with the same value
}

// Use is one line of a key's history.
type Use struct {
	Agent   string
	Note    string
	Project string   // where, empty if it wasn't in a project
	Params  []string // which parameters, empty if nobody knows
	Times   int64
	At      int64
	Old     bool // it was for a value that has been replaced since
}

// By says who does something with a key, where and what for.
type By struct {
	Agent, Project, Note string
}

// Replaced is the Agent of the line that says a key was replaced. Its Note is
// how many files changed.
const Replaced = "memrc"

// Input is a parameter to save. Exactly one of Plain, Guess and Value is set.
type Input struct {
	Name  string
	Plain string
	Guess int64  // a k-number
	Value []byte // a secret value
}

var (
	paramName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	hushHush  = regexp.MustCompile(`(?i)password|passwd|secret|token|api_?key|private_?key|access_?key|credential|(^|_)(pwd|pass|key)$`)
	harmless  = regexp.MustCompile(`(?i)_(url|uri|id|host|name|user|path|file|dir|endpoint|type|ttl|region)$`)
)

func (i Input) check() error {
	if !paramName.MatchString(i.Name) {
		return fmt.Errorf("%q can't be a parameter name; use letters, digits and underscores", i.Name)
	}
	if i.Plain != "" && (text.HasKey(i.Plain) || hushHush.MatchString(i.Name) && !harmless.MatchString(i.Name)) {
		return fmt.Errorf("%s: %w", i.Name, ErrExposed)
	}
	return nil
}

func cleanName(name string) (string, error) {
	name = text.OneLine(name)
	if n := len([]rune(name)); n == 0 || n > 60 {
		return "", errors.New("a key needs a name of up to 60 characters")
	}
	if text.HasKey(name) {
		return "", ErrInNote
	}
	return name, nil
}

// cleanNote checks a note. values are what must not appear in it.
func cleanNote(note string, values ...[]byte) (string, error) {
	note = text.OneLine(note)
	if note == "" {
		return "", ErrNoNote
	}
	for _, v := range values {
		if len(v) >= minMask && strings.Contains(note, string(v)) {
			return "", ErrInNote
		}
	}
	if text.HasKey(note) {
		return "", ErrInNote
	}
	return text.Clip(note, MaxNote), nil
}
