package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
	"github.com/zriyox/memrc/internal/text"
)

// Whatever goes into a conversation stays there. A memory comes up once, so
// reminders grow with what the conversation is about, not with how long it is;
// a turn still gets only a few, and conversationTokens is a fuse for the day
// something goes wrong.
const (
	turnTokens         = 300
	conversationTokens = 10000
	recapTokens        = 400
	pastWarnings       = 5
	keepTold           = 30 * 24 * time.Hour
)

// told is what one conversation was reminded of. It's kept in a file next to
// the sandbox inbox, because a sandbox may not write the database but can
// write there, and without it the same thing would come up every turn.
type told struct {
	IDs    []string `json:"ids"`
	Tokens int      `json:"tokens"`
	Full   bool     `json:"full"`
	Warned int      `json:"warned"`
	// Asked is the last thing said that got the warning. Antigravity asks again
	// before every step it takes, with the same words.
	Asked string `json:"asked,omitempty"`
	// Shorter means the conversation was made shorter and hasn't been told since.
	Shorter bool `json:"shorter,omitempty"`

	path string
}

func toldDir() string { return home.Inbox() + "-told" }

func loadTold(session string) told {
	t := told{path: filepath.Join(toldDir(), short(session)+".json")}
	if inbox.Own(toldDir()) != nil { // someone else's folder says nothing we'd believe
		return t
	}
	if b, err := os.ReadFile(t.path); err == nil {
		json.Unmarshal(b, &t)
	}
	return t
}

// short names something without saying what it is.
func short(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:12])
}

func (t told) save() error {
	dir := filepath.Dir(t.path)
	if err := inbox.Own(dir); err != nil {
		return err
	}
	forgetOldTold(dir)
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), t.path)
}

// forgetOldTold removes what conversations from long ago were told.
func forgetOldTold(dir string) {
	all, _ := os.ReadDir(dir)
	for _, e := range all {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > keepTold {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// pastWords are how people ask about what was settled before. An agent that
// finds nothing then tends to make it up.
var pastWords = []string{
	"之前", "上次", "以前", "约定", "定过", "说过", "讲过", "记得", "为什么这样", "为啥这样", "团队说", "规定", "惯例",
	"last time", "we decided", "we agreed", "as agreed", "you remember", "told you", "why did we", "convention",
}

func asksAboutPast(said string) bool {
	low := strings.ToLower(said)
	for _, w := range pastWords {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

// lessSure goes before memories named by title only.
const lessSure = "Less sure, titles only. Read one if it fits:"

// recalled is what the user just said brings to mind. Trouble with it is no
// reason to miss a key, so it only logs.
func recalled(ctx context.Context, app *core.App, in hookInput) []string {
	start := time.Now()
	session := in.session()
	if session == "" { // nothing to stop it repeating itself
		return nil
	}
	t := loadTold(session)
	here := ""
	if filepath.IsAbs(in.Cwd) {
		if p, err := app.Projects.Resolve(ctx, in.Cwd); err != nil {
			logRun("memrc hook recall", 0, err)
		} else if p != nil {
			here = p.ID
		}
	}
	skip := map[string]bool{}
	for _, id := range t.IDs {
		skip[id] = true
	}
	all, err := app.Search.Recall(ctx, in.Prompt, here, skip)
	if err != nil {
		logRun("memrc hook recall", time.Since(start), err)
		return nil
	}
	again := ""
	if t.Shorter {
		again = t.recap(ctx, app)
	}
	head := fmt.Sprintf("memrc: may bear on what the user just said. Use %s show with a matching ID below before relying on it.", myName())
	out := []string{head}
	used := text.Estimate(head)
	var shown, known, held []string
	unsure := false
	for _, r := range all {
		ref := r.Memory.Ref()
		if r.Told {
			known = append(known, ref)
			continue
		}
		line := ref + " " + text.OneLine(r.Memory.Title)
		if r.Snippet != "" {
			line += " — " + r.Snippet
		}
		cost := text.Estimate(line) + 1
		if r.Maybe && !unsure {
			cost += text.Estimate(lessSure) + 1
		}
		if t.Full || used+cost > turnTokens || t.Tokens+used+cost > conversationTokens {
			held = append(held, ref)
			continue
		}
		if r.Maybe && !unsure {
			out, unsure = append(out, lessSure), true
		}
		out, used = append(out, line), used+cost
		shown = append(shown, ref)
		t.IDs = append(t.IDs, r.Memory.ID)
	}
	if len(shown) == 0 {
		out, used = nil, 0
	}
	if !t.Full && t.Tokens+used+turnTokens > conversationTokens {
		t.Full = true
		note := fmt.Sprintf("memrc: that's all the reminding for this conversation. From here on, search yourself: %s recall \"words\"", myName())
		out, used = append(out, note), used+text.Estimate(note)
	}
	past := asksAboutPast(in.Prompt)
	asked := short(in.Prompt)
	if past && len(shown)+len(known)+len(held) == 0 && t.Warned < pastWarnings && t.Asked != asked {
		t.Warned, t.Asked = t.Warned+1, asked
		note := fmt.Sprintf("memrc: this may be about something settled before, and nothing saved clearly fits. Search first: %s recall \"words\". "+
			"If that finds nothing, say you don't know. Don't claim it was agreed.", myName())
		out, used = append(out, note), used+text.Estimate(note)
	}
	logNote("memrc hook recall", time.Since(start), fmt.Sprintf("said %d characters, new [%s], known [%s], held back [%s], about the past %v, %d tokens, %d so far",
		len([]rune(in.Prompt)), strings.Join(shown, " "), strings.Join(known, " "), strings.Join(held, " "), past, used, t.Tokens+used))
	if again != "" {
		out = append([]string{strings.TrimSpace(again)}, out...)
	}
	if len(out) == 0 {
		return nil
	}
	t.Tokens += used
	if err := t.save(); err != nil {
		logRun("memrc hook recall", 0, err)
		return nil // without a count it would say the same again next time
	}
	return []string{strings.Join(out, "\n")}
}

// recap is for a conversation that was just made shorter: what it was reminded
// of is gone from it, so the titles are said again, and counting starts over.
func (t *told) recap(ctx context.Context, app *core.App) string {
	t.Tokens, t.Full, t.Warned, t.Asked, t.Shorter = 0, false, 0, "", false
	out := []string{"\nEarlier in this conversation you were reminded of:"}
	used := 0
	for i := len(t.IDs) - 1; i >= 0; i-- { // the latest first
		m, err := app.Memories.Get(ctx, t.IDs[i])
		if err != nil || m.State != "live" {
			continue
		}
		line := m.Ref() + " " + text.OneLine(m.Title)
		if used += text.Estimate(line) + 1; used > recapTokens {
			break
		}
		out = append(out, line)
	}
	if len(out) == 1 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// afterShorter is recap for agents that say when a conversation was made
// shorter: Claude and Codex start the session again. room is how many
// characters are left of what the agent will read; without enough of it, the
// recap waits for the next thing the user says.
func afterShorter(ctx context.Context, app *core.App, session string, room int) string {
	if session == "" {
		return ""
	}
	t := loadTold(session)
	if len(t.IDs) == 0 {
		return ""
	}
	s := t.recap(ctx, app)
	if utf8.RuneCountInString(s) > room {
		t = loadTold(session)
		t.Shorter, s = true, ""
	}
	if err := t.save(); err != nil {
		logRun("memrc hook recall", 0, err)
	}
	return s
}

// beforeShorter is for Gemini CLI, which only says that it's about to. Nothing
// can be said then, so it's left for the next thing the user says.
func beforeShorter(_ context.Context, _ *core.App, in hookInput) (string, error) {
	session := in.session()
	if session == "" {
		return "", nil
	}
	t := loadTold(session)
	if len(t.IDs) == 0 {
		return "", nil
	}
	t.Shorter = true
	return "", t.save()
}
