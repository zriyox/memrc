package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/internal/home"
)

// agentReads is how much of what a hook says Claude takes; the rest is cut off.
const agentReads = 9900

// hookLimit is how long a hook may keep an agent waiting.
const hookLimit = time.Second

// hookInput is the part we need of what agents send on standard input.
type hookInput struct {
	Cwd       string `json:"cwd"`
	SessionID string `json:"session_id"`
	Prompt    string `json:"prompt"`
	Event     string `json:"hook_event_name"`
	Source    string `json:"source"` // why a session starts: "compact" after it was made shorter

	// What Antigravity calls them.
	Folders      []string `json:"workspacePaths"`
	LastInput    string   `json:"lastUserInput"`
	Conversation string   `json:"conversationId"`
}

// hooks are what agents can call. Each returns text for the agent to read.
var hooks = map[string]func(ctx context.Context, app *core.App, in hookInput) (string, error){
	"session-start": startSession,
	"prompt":        readPrompt,
	"pre-compress":  beforeShorter,
}

// hookEvents is what agents call the same hooks.
var hookEvents = map[string]string{"session-start": "SessionStart", "prompt": "UserPromptSubmit", "pre-compress": "PreCompress"}

func isHook(args []string) bool { return len(args) > 1 && args[1] == "hook" }

// runHook never fails and never keeps an agent waiting. Whatever goes wrong, it
// prints nothing and exits 0, and the agent carries on as if we weren't here.
func runHook() {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), hookLimit)
	defer cancel()
	done := make(chan error, 1)
	var out bytes.Buffer
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("hook crashed: %v", r)
			}
		}()
		done <- hook(ctx, os.Args[2:], os.Stdin, &out)
	}()
	var err error
	select {
	case err = <-done:
		if err == nil {
			os.Stdout.Write(out.Bytes())
		}
	case <-ctx.Done():
		err = errors.New("hook took too long")
	}
	logRun("memrc hook", time.Since(start), err)
}

func hook(ctx context.Context, args []string, stdin io.Reader, out io.Writer) error {
	if len(args) == 0 || hooks[args[0]] == nil {
		return errors.New("unknown hook")
	}
	for i, a := range args {
		if a == "--agent" && i+1 < len(args) {
			os.Setenv("MEMRC_AGENT", args[i+1])
		}
	}
	// A hook isn't the moment to create anything.
	if _, err := os.Stat(filepath.Join(home.Dir(), "memrc.db")); err != nil {
		return err
	}
	var in hookInput
	if err := json.NewDecoder(io.LimitReader(stdin, 8<<20)).Decode(&in); err != nil {
		return fmt.Errorf("read hook input: %w", err)
	}
	steps := slices.Contains(args, "--steps")
	if steps {
		in.Prompt = in.LastInput
		if in.Cwd == "" && len(in.Folders) > 0 {
			in.Cwd = in.Folders[0]
		}
	}
	app, err := core.Open(home.Dir())
	if err != nil {
		return err
	}
	defer app.Close()
	text, err := hooks[args[0]](ctx, app, in)
	if err != nil || text == "" || steps && saidAlready(ctx, app, in.Conversation, text) {
		return err
	}
	// Always JSON: Codex drops plain text that happens to start with a bracket.
	var answer any = map[string]any{
		"hookSpecificOutput": map[string]string{"hookEventName": cmp.Or(in.Event, hookEvents[args[0]]), "additionalContext": text},
	}
	if steps {
		message := map[string]string{"systemMessage": text}
		answer = map[string]any{"injectSteps": []any{map[string]any{"systemMessage": message}}}
	}
	e := json.NewEncoder(out)
	e.SetEscapeHTML(false)
	return e.Encode(answer)
}

// saidAlready is for Antigravity, which asks again before every step it takes,
// and keeps every answer.
func saidAlready(ctx context.Context, app *core.App, conversation, text string) bool {
	const key = "gemini_said"
	sum := sha256.Sum256([]byte(conversation + "\n" + text))
	now := hex.EncodeToString(sum[:8])
	if before, err := app.Setting(ctx, key); err != nil || before == now {
		return err == nil
	}
	if err := app.SaveSetting(ctx, key, now); err != nil {
		logRun("memrc hook", 0, err)
	}
	return false
}

func startSession(ctx context.Context, app *core.App, in hookInput) (string, error) {
	if !filepath.IsAbs(in.Cwd) {
		return "", errors.New("the agent didn't say which folder it's in")
	}
	// Slightly old memories are better than none, so syncing doesn't get all the
	// time there is.
	syncCtx, cancel := context.WithTimeout(ctx, hookLimit/2)
	defer cancel()
	if _, err := app.Sync(syncCtx); err != nil {
		logRun("memrc hook sync", 0, err)
	}
	p, err := app.Projects.Resolve(ctx, in.Cwd)
	if err != nil {
		return "", err
	}
	teamCtx, stopTeam := spareTime(ctx, 250*time.Millisecond)
	defer stopTeam()
	if err := app.CatchUp(teamCtx, p); err != nil {
		logRun("memrc hook team", 0, err)
	}
	b, err := app.Startup(ctx, p, myName())
	if err != nil {
		return "", err
	}
	startTold(ctx, app, in.session())
	if err := app.Team.Began(ctx, in.session()); err != nil {
		logRun("memrc hook team", 0, err)
	}
	if in.Source == "compact" {
		return b.Text + afterShorter(ctx, app, in.session(), agentReads-utf8.RuneCountInString(b.Text)), nil
	}
	return b.Text, nil
}

// spareTime leaves reserve at the end of ctx for local database reads, so a
// slow or unreachable team server never drops local memories on the floor.
func spareTime(ctx context.Context, reserve time.Duration) (context.Context, context.CancelFunc) {
	if end, ok := ctx.Deadline(); ok {
		if left := time.Until(end) - reserve; left > 0 {
			return context.WithTimeout(ctx, left)
		}
		return context.WithTimeout(ctx, time.Millisecond)
	}
	return context.WithCancel(ctx)
}

// session is what the agent calls this conversation.
func (in hookInput) session() string { return cmp.Or(in.SessionID, in.Conversation) }

// teamNews is what colleagues changed since the user's last message.
func teamNews(ctx context.Context, app *core.App, in hookInput) (string, error) {
	if all, err := app.Team.Teams(ctx); err != nil || len(all) == 0 || !filepath.IsAbs(in.Cwd) {
		return "", err
	}
	p, err := app.Projects.Resolve(ctx, in.Cwd)
	if err != nil {
		return "", err
	}
	teamCtx, stopTeam := spareTime(ctx, 300*time.Millisecond)
	defer stopTeam()
	if err := app.CatchUp(teamCtx, nil); err != nil {
		logRun("memrc hook team", 0, err)
	}
	return app.News(ctx, in.session(), p)
}

// readPrompt notices keys in what the user just sent, and tells what's new.
func readPrompt(ctx context.Context, app *core.App, in hookInput) (string, error) {
	agent, _ := caller()
	found, err := app.Secrets.Guess(ctx, in.Prompt, agent)
	if err != nil {
		return "", err
	}
	out := append(news(ctx, app, in), recalled(ctx, app, in)...)
	for _, g := range found {
		switch {
		case g.Old:
			out = append(out, fmt.Sprintf("memrc: the user just pasted an old value of %s, which has been replaced since. Tell them.", g.Have))
		case g.Have != "":
			out = append(out, fmt.Sprintf("memrc: the user just pasted a key memrc has already: %s. Never repeat the value.", g.Have))
		default:
			out = append(out, fmt.Sprintf("memrc: the user just pasted something that looks like a key (%s, %d characters).\n"+
				"If it is one: %s secret save \"name of the service\" --param NAME=@%s --note \"why\"\n"+
				"Never repeat the value. Use the parameter name.", g.Ref(), g.Length, myName(), g.Ref()))
		}
	}
	return strings.Join(out, "\n"), nil
}

// news reports what changed in a team or in another local session. Trouble
// with it is no reason to miss a key.
func news(ctx context.Context, app *core.App, in hookInput) []string {
	var out []string
	if s, err := teamNews(ctx, app, in); err != nil {
		logRun("memrc hook team", 0, err)
	} else if s != "" {
		out = append(out, s)
	}
	return append(out, localNews(ctx, app, in)...)
}

// hookCmd only exists for --help. Hooks are handled before cobra gets a say, so
// that not even a typo in the flags can make one fail.
func hookCmd() *cobra.Command {
	return &cobra.Command{Use: "hook", Short: "Called by agents, not by people", Hidden: true, Run: func(*cobra.Command, []string) {}}
}
