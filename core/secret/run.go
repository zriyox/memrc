package secret

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
	"github.com/zriyox/memrc/internal/vault"
)

// NoteKind marks inbox notes that are about using a key.
const NoteKind = "key-use"

// useNote is a use waiting to be stored.
type useNote struct {
	Kind, Secret, Agent, Note, Project string
	Params                             []string
	At                                 int64
}

// Run runs a command with a key's parameters in its environment, and returns
// its exit code. The values never reach the caller: if the command prints one,
// it comes out as ***. only picks parameters; nil means all of them.
func (s *Service) Run(ctx context.Context, ref string, by By, only, argv []string, stdout, stderr io.Writer) (int, error) {
	if len(argv) == 0 {
		return 0, errors.New("what should it run? memrc secret run <name> --note <what for> -- <command>")
	}
	id, err := idOf(ctx, s.db.Read(), ref)
	if err != nil {
		return 0, err
	}
	env, values, err := s.open(ctx, id, only)
	if err != nil {
		return 0, err
	}
	defer wipe(values)
	if by.Note, err = cleanNote(by.Note, values...); err != nil {
		return 0, err
	}
	by.Agent = who(by.Agent)
	// Written down first: a key must never be used without leaving a trace.
	if err := s.trace(ctx, id, by, usedIn(argv, env)); err != nil {
		return 0, err
	}
	return execute(argv, env, values, stdout, stderr)
}

// usedIn says which parameters a command mentions. One that mentions none may
// read any of them, so then it's all.
func usedIn(argv, env []string) []string {
	var all, used []string
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		all = append(all, name)
		word := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
		if slices.ContainsFunc(argv, word.MatchString) {
			used = append(used, name)
		}
	}
	if len(used) == 0 {
		return all
	}
	return used
}

// open unlocks a key's parameters: the ones in only, or all.
func (s *Service) open(ctx context.Context, id string, only []string) (env []string, values [][]byte, err error) {
	rows, err := params(ctx, s.db.Read(), id)
	if err != nil {
		return nil, nil, err
	}
	for _, name := range only {
		if !slices.ContainsFunc(rows, func(r row) bool { return r.name == name }) {
			return nil, nil, fmt.Errorf("%s: %w", name, ErrNoParam)
		}
	}
	for _, r := range rows {
		if len(only) > 0 && !slices.Contains(only, r.name) {
			continue
		}
		if !r.secret() {
			env = append(env, r.name+"="+r.plain.String)
			continue
		}
		v, err := s.vault(ctx)
		if err != nil {
			return nil, nil, err
		}
		value, err := s.value(ctx, v, r)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", r.name, err)
		}
		env, values = append(env, r.name+"="+string(value)), append(values, value)
	}
	return env, values, nil
}

// value unlocks one parameter, following it to where the value is kept.
func (s *Service) value(ctx context.Context, v *vault.Vault, r row) ([]byte, error) {
	if r.sameSecret != "" {
		var err error
		if r, err = param(ctx, s.db.Read(), r.sameSecret, r.sameName); err != nil {
			return nil, err
		}
	}
	return v.Open(r.cipher, bind(r.secretID, r.name))
}

// Lend unlocks one value for as long as fn runs.
func (s *Service) Lend(ctx context.Context, ref, name string, fn func(value []byte) error) error {
	id, err := idOf(ctx, s.db.Read(), ref)
	if err != nil {
		return err
	}
	p, err := param(ctx, s.db.Read(), id, name)
	if err != nil {
		return err
	}
	if !p.secret() {
		return fn([]byte(p.plain.String))
	}
	v, err := s.vault(ctx)
	if err != nil {
		return err
	}
	value, err := s.value(ctx, v, p)
	if err != nil {
		return err
	}
	defer clear(value)
	return fn(value)
}

func (s *Service) trace(ctx context.Context, id string, by By, params []string) error {
	now := time.Now().UnixMilli()
	if !s.db.ReadOnly() {
		return s.db.Tx(ctx, func(tx *sql.Tx) error { return recordUse(ctx, tx, id, by, params, now) })
	}
	body, err := json.Marshal(useNote{NoteKind, id, by.Agent, by.Note, by.Project, params, now})
	if err != nil {
		return err
	}
	if inbox.Put(home.Inbox(), body) != nil {
		return ErrUntraced
	}
	return nil
}

// Take stores a use that was noted in a sandbox.
func (s *Service) Take(ctx context.Context, body []byte) error {
	var n useNote
	if json.Unmarshal(body, &n) != nil {
		return inbox.Bad
	}
	if n.Kind == SaveKind {
		return s.takeSave(ctx, body)
	}
	note, err := cleanNote(n.Note)
	if err != nil {
		return inbox.Bad
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		id, err := idOf(ctx, tx, n.Secret)
		if err != nil {
			return inbox.Bad
		}
		return recordUse(ctx, tx, id, By{n.Agent, n.Project, note}, n.Params, n.At)
	})
}

// execute runs a command to the end.
func execute(argv, env []string, values [][]byte, stdout, stderr io.Writer) (int, error) {
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = append(os.Environ(), env...)
	out, errs := newMasker(stdout, values), newMasker(stderr, values)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, out, errs
	c.WaitDelay = 2 * time.Second // for something it left running that still holds its output
	// Ctrl-C reaches the command directly. We have to outlive it, to pass on how
	// it ended.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	if err := c.Start(); err != nil {
		return 0, err
	}
	go func() {
		for sig := range signals {
			if sig != os.Interrupt {
				c.Process.Signal(sig)
			}
		}
	}()
	err := c.Wait()
	if err := errors.Join(out.Close(), errs.Close()); err != nil {
		return 0, err
	}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		if st, ok := exit.Sys().(syscall.WaitStatus); ok && st.Signaled() {
			return 128 + int(st.Signal()), nil
		}
		return exit.ExitCode(), nil
	case errors.Is(err, exec.ErrWaitDelay):
		return 0, nil
	}
	return 0, err
}
