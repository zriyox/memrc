// Command memrc is the command line agents and people use.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/core/secret"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
)

var version = "0.1.0-dev"

// errSimilar is how add says it needs an answer. The question is already on
// screen, so there's nothing more to print.
var errSimilar = errors.New("similar")

// exitCode passes on how a command run with a key ended.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

// exitCodes are part of the interface: agents and the skill rely on them.
var exitCodes = []struct {
	err  error
	code int
}{
	{errSimilar, 3},
	{memory.ErrNotFound, 4},
	{secret.ErrNotFound, 4},
	{team.ErrNoDoc, 4},
	{memory.ErrLooksSecret, 5},
	{db.ErrBusy, 6},
	{memory.ErrChangedLater, 7},
	{db.ErrNewerDB, 8},
	{memory.ErrClaudeOwned, 9},
}

func main() {
	if isHook(os.Args) {
		runHook()
		return
	}
	start := time.Now()
	cmd, err := root().ExecuteC()
	logRun(cmd.CommandPath(), time.Since(start), err)
	if err == nil {
		return
	}
	if quiet := exitCode(0); !errors.Is(err, errSimilar) && !errors.As(err, &quiet) {
		fmt.Fprintln(os.Stderr, "memrc:", err)
	}
	if errors.Is(err, db.ErrDamaged) {
		adviseRestore()
	}
	var code exitCode
	if errors.As(err, &code) {
		os.Exit(int(code))
	}
	for _, e := range exitCodes {
		if errors.Is(err, e.err) {
			os.Exit(e.code)
		}
	}
	os.Exit(1)
}

func root() *cobra.Command {
	c := &cobra.Command{
		Use: "memrc", Short: "One memory for all your AIs", Version: version,
		SilenceUsage: true, SilenceErrors: true, CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	c.PersistentFlags().Bool("json", false, "print JSON")
	c.AddCommand(addCmd(), showCmd(), listCmd(), recallCmd(), indexCmd(), hookCmd(), archiveCmd(), restoreCmd(), scopeCmd(), pinCmd(true), pinCmd(false),
		shareCmd(), unshareCmd(), teamCmd(), docCmd(), logCmd(), undoCmd(), linkCmd(), unlinkCmd(), checkCmd(), secretCmd(), keyCmd(), setupCmd(), exportCmd(), doctorCmd())
	return c
}

// session is what a command works with.
type session struct {
	*core.App
	project *project.Project // nil outside any project
	dir     string
	json    bool
	agent   string // empty when it's a person
	thread  string
}

// with opens memrc, catches up with what happened elsewhere, runs the command
// and tidies up.
func with(run func(ctx context.Context, s *session, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		app, err := core.Open(home.Dir())
		if err != nil {
			return err
		}
		defer app.Close()
		s := &session{App: app}
		s.json, _ = cmd.Flags().GetBool("json")
		s.agent, s.thread = caller()
		if s.dir, err = os.Getwd(); err != nil {
			return err
		}
		// Being a little out of date beats refusing to answer.
		if _, err := app.Sync(ctx); err != nil && !errors.Is(err, db.ErrBusy) {
			fmt.Fprintln(os.Stderr, "memrc: couldn't read Claude's latest memories:", err)
		}
		if s.project, err = app.Projects.Resolve(ctx, s.dir); err != nil {
			return err
		}
		if err := run(ctx, s, args); err != nil {
			return err
		}
		// The team's server may be down. It gets this next time.
		s.catchUp(ctx)
		// The command itself worked, so a failed backup is only worth a warning.
		if err := app.Tidy(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "memrc: couldn't make today's backup:", err)
		}
		return nil
	}
}

// caller works out which agent is running us. An agent started by another
// agent sees both sets of variables, so the more specific ones go first.
func caller() (agent, thread string) {
	switch {
	case os.Getenv("MEMRC_AGENT") != "":
		return os.Getenv("MEMRC_AGENT"), os.Getenv("MEMRC_THREAD")
	case os.Getenv("CODEX_THREAD_ID") != "":
		return "codex", os.Getenv("CODEX_THREAD_ID")
	case os.Getenv("CODEX_SANDBOX") != "":
		return "codex", ""
	case os.Getenv("ANTIGRAVITY_CONVERSATION_ID") != "":
		return "gemini", os.Getenv("ANTIGRAVITY_CONVERSATION_ID")
	case os.Getenv("GEMINI_CLI") != "":
		return "gemini", ""
	case os.Getenv("CLAUDECODE") != "":
		return "claude", os.Getenv("CLAUDE_CODE_SESSION_ID")
	}
	return "", ""
}

func (s *session) who() string {
	if s.agent == "" {
		return "you"
	}
	return s.agent
}

func adviseRestore() {
	backups := db.Backups(home.Dir() + "/backup")
	if len(backups) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "Your latest backup can be put back with:\n  cp -p %q %q\n", backups[0], home.Dir()+"/memrc.db")
}
