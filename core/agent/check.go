package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/run"
)

// Things Check looks at.
const (
	CheckConfig = "config" // our settings are in place
	CheckTrust  = "trust"  // the user approved the hooks
	CheckHook   = "hook"   // the hooks run
	CheckStore  = "store"  // memories can be read and written
)

// Outcomes of a check.
const (
	OK   = "ok"
	Bad  = "bad"
	Skip = "skip" // couldn't tell
)

// Result is one line of a check.
type Result struct {
	What    string `json:"what"`
	Outcome string `json:"outcome"`
	N       int    `json:"n,omitempty"` // memories, for CheckStore
	Detail  string `json:"detail,omitempty"`
}

// Check finds out whether taking an agent over really worked, and updates its
// state to match.
func (s *Service) Check(ctx context.Context, id string) ([]Result, error) {
	a, err := s.find(id)
	if err != nil {
		return nil, err
	}
	now, err := state(ctx, s.db.Read(), id)
	if err != nil {
		return nil, err
	}
	dirs, err := a.Dirs(ctx)
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("%s: %w", a.Name(), ErrMissing)
	}
	store := s.checkStore(ctx)
	if now == Off {
		return []Result{{What: CheckConfig, Outcome: Skip}, store}, nil
	}
	results := []Result{s.checkConfig(ctx, id)}
	if id == "codex" {
		results = append(results, s.checkTrust(ctx, dirs[0]))
	}
	results = append(results, s.checkHook(ctx, id), store)
	return results, setState(ctx, s.db, id, verdict(results))
}

func verdict(results []Result) string {
	st := On
	for _, r := range results {
		switch {
		case r.Outcome == OK:
		case r.What == CheckTrust && st == On:
			st = Waiting
		case r.What != CheckTrust:
			st = Error
		}
	}
	return st
}

// inPlace is true when taking over again would change nothing.
func (s *Service) inPlace(ctx context.Context, id string) (bool, error) {
	a, err := s.find(id)
	if err != nil {
		return false, err
	}
	files, err := s.planOn(ctx, a)
	if err != nil {
		return false, nil // gone or unreadable is just another way to not be in place
	}
	for _, f := range files {
		for _, c := range f.changes {
			// The note is in a file people edit all the time. It's nice to have.
			if c.kind != kindNote {
				return false, nil
			}
		}
	}
	return true, nil
}

func (s *Service) checkConfig(ctx context.Context, id string) Result {
	ok, err := s.inPlace(ctx, id)
	if err != nil || !ok {
		return Result{What: CheckConfig, Outcome: Bad, Detail: "some of memrc's settings are missing; turn it off and on again"}
	}
	return Result{What: CheckConfig, Outcome: OK}
}

// checkHook runs the hook the way the agent would.
func (s *Service) checkHook(ctx context.Context, id string) Result {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	in, _ := json.Marshal(map[string]string{"cwd": home.User()}) // which is no project, so this registers none
	c := run.Hidden(exec.CommandContext(ctx, s.Program(), "hook", "session-start", "--agent", id))
	c.Env = append(os.Environ(), "MEMRC_HOME="+s.home)
	c.Stdin = bytes.NewReader(in)
	out, err := c.Output()
	var answer struct {
		HookSpecificOutput struct{ AdditionalContext string }
	}
	if err != nil || json.Unmarshal(out, &answer) != nil || !strings.HasPrefix(answer.HookSpecificOutput.AdditionalContext, "memrc") {
		return Result{What: CheckHook, Outcome: Bad, Detail: "the hook printed nothing; memrc's log may say why"}
	}
	return Result{What: CheckHook, Outcome: OK}
}

func (s *Service) checkStore(ctx context.Context) Result {
	n, err := s.memories.TryOut(ctx)
	if err != nil {
		return Result{What: CheckStore, Outcome: Bad, Detail: err.Error()}
	}
	return Result{What: CheckStore, Outcome: OK, N: n}
}

// checkTrust asks Codex whether it will run our hooks. Codex silently skips
// ones the user hasn't approved, so nothing else would tell.
func (s *Service) checkTrust(ctx context.Context, dir string) Result {
	program, err := findCodex(ctx)
	if err != nil {
		return Result{What: CheckTrust, Outcome: Skip, Detail: "can't find the codex command"}
	}
	status, err := hookTrust(ctx, program, dir)
	if err != nil {
		return Result{What: CheckTrust, Outcome: Skip, Detail: err.Error()}
	}
	for _, e := range (codex{}).edits(dir, s.Program()) {
		if e.kind == kindHook && status[e.hook.Command] != "trusted" && status[e.hook.Command] != "managed" {
			return Result{What: CheckTrust, Outcome: Bad, Detail: "in Codex, type /hooks and approve the two from memrc"}
		}
	}
	return Result{What: CheckTrust, Outcome: OK}
}

// findCodex looks for the codex command. An app opened from the Finder has
// almost no PATH, so it may have to ask a login shell.
func findCodex(ctx context.Context) (string, error) {
	if p, err := exec.LookPath("codex"); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		return "", errors.New("codex not found")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, loginShell(), "-lc", "command -v codex").Output()
	lines := strings.Fields(string(out))
	if err != nil || len(lines) == 0 {
		return "", errors.New("codex not found")
	}
	return lines[len(lines)-1], nil
}

func loginShell() string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	return "/bin/sh"
}
