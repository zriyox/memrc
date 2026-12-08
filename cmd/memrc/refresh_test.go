package main

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zriyox/memrc/internal/confedit"
	"github.com/zriyox/memrc/skills"
)

// asIfOld makes it look as if an older memrc had taken the agents over.
func (b *box) asIfOld(skill, note string) {
	b.t.Helper()
	d, err := sql.Open("sqlite", filepath.Join(b.home, ".memrc", "memrc.db"))
	if err != nil {
		b.t.Fatal(err)
	}
	defer d.Close()
	run := func(query string, args ...any) {
		if _, err := d.Exec(query, args...); err != nil {
			b.t.Fatal(err)
		}
	}
	for path, body := range b.snapshot() {
		old := strings.ReplaceAll(strings.ReplaceAll(body, skills.Memrc, skill), strings.TrimSpace(skills.Note), note)
		if old == body {
			continue
		}
		b.file(path, old)
		run(`UPDATE takeover_file SET after = ? WHERE path = ?`, confedit.Fingerprint([]byte(old)), filepath.Join(b.home, path))
	}
	run(`UPDATE takeover_change SET after = ? WHERE kind = 'file'`, skill)
	run(`UPDATE takeover_change SET after = ? WHERE kind = 'note'`, note)
}

func TestAnUpdateReachesTheAgents(t *testing.T) {
	b := agentBox(t)
	before := b.snapshot()
	for _, a := range []string{"codex", "claude", "gemini"} {
		b.ok("link", a, "--yes")
	}
	linked := b.snapshot()
	b.asIfOld("the old skill\n", "the old note")
	old := b.snapshot()
	if old[".claude/skills/memrc/SKILL.md"] != "the old skill\n" || !strings.Contains(old[".claude/CLAUDE.md"], "the old note") {
		t.Fatal("the test itself is wrong")
	}
	b.ok("setup")
	b.same(linked, "after updating")
	b.ok("setup")
	b.same(linked, "after updating again")
	for _, a := range []string{"codex", "claude", "gemini"} {
		b.ok("unlink", a, "--yes")
	}
	b.same(before, "after unlinking")
}

func TestAnUpdateLeavesWhatTheUserWrote(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "claude", "--yes")
	b.asIfOld("the old skill\n", "the old note")
	b.file(".claude/skills/memrc/SKILL.md", "the old skill, and some of my own\n")
	rules := b.snapshot()[".claude/CLAUDE.md"] + "\nAnd never use tabs.\n"
	b.file(".claude/CLAUDE.md", rules)
	b.ok("setup")
	now := b.snapshot()
	if got := now[".claude/skills/memrc/SKILL.md"]; got != "the old skill, and some of my own\n" {
		t.Errorf("the skill is now %q", got)
	}
	want := strings.ReplaceAll(rules, "the old note", strings.TrimSpace(skills.Note))
	if got := now[".claude/CLAUDE.md"]; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAnUpdateDoesNotTouchAgentsThatAreOff(t *testing.T) {
	b := agentBox(t)
	b.file(".claude/skills/memrc/SKILL.md", "mine\n")
	before := b.snapshot()
	b.ok("setup")
	b.same(before, "after setup")
}

// beforeNewHook makes it look as if a memrc from before the PreCompress hook
// had taken Gemini over: the hook isn't in the file, nor in what was written
// down, and the file counts as untouched since.
func (b *box) beforeNewHook() {
	b.t.Helper()
	const path = ".gemini/settings.json"
	var settings map[string]any
	if err := json.Unmarshal([]byte(b.snapshot()[path]), &settings); err != nil {
		b.t.Fatal(err)
	}
	delete(settings["hooks"].(map[string]any), "PreCompress")
	old, _ := json.MarshalIndent(settings, "", "  ")
	b.file(path, string(old)+"\n")
	d, err := sql.Open("sqlite", filepath.Join(b.home, ".memrc", "memrc.db"))
	if err != nil {
		b.t.Fatal(err)
	}
	defer d.Close()
	for query, args := range map[string][]any{
		`DELETE FROM takeover_change WHERE agent = 'gemini' AND key = 'PreCompress'`: nil,
		`UPDATE takeover_file SET after = ? WHERE path = ?`:                          {confedit.Fingerprint(append(old, '\n')), filepath.Join(b.home, path)},
	} {
		if r, err := d.Exec(query, args...); err != nil {
			b.t.Fatal(err)
		} else if n, _ := r.RowsAffected(); n != 1 {
			b.t.Fatalf("%s changed %d rows", query, n)
		}
	}
	if strings.Contains(b.snapshot()[path], ourNewHook) {
		b.t.Fatal("the test itself is wrong")
	}
}

const ourNewHook = "hook pre-compress --agent gemini"

func TestAnUpdateGivesGeminiTheHookItDidNotHave(t *testing.T) {
	b := agentBox(t)
	before := b.snapshot()
	for _, a := range []string{"codex", "gemini"} {
		b.ok("link", a, "--yes")
	}
	linked := b.snapshot()
	if !strings.Contains(linked[".gemini/settings.json"], ourNewHook) {
		t.Fatalf("linking doesn't add it:\n%s", linked[".gemini/settings.json"])
	}
	b.beforeNewHook()
	// What the user made of our skill is theirs.
	const skill = ".gemini/skills/memrc/SKILL.md"
	mine := linked[skill] + "\nMy own line.\n"
	b.file(skill, mine)
	b.ok("setup")
	now := b.snapshot()
	if strings.Count(now[".gemini/settings.json"], ourNewHook) != 1 || !strings.Contains(now[".gemini/settings.json"], "other-tool prompt") {
		t.Fatalf("after updating:\n%s", now[".gemini/settings.json"])
	}
	if now[skill] != mine {
		t.Fatal("the skill the user changed was replaced")
	}
	if now[".codex/hooks.json"] != linked[".codex/hooks.json"] { // Codex would ask to approve them again
		t.Fatal("Codex's hooks were touched")
	}
	b.ok("setup")
	if again := b.snapshot(); again[".gemini/settings.json"] != now[".gemini/settings.json"] {
		t.Fatal("updating again changed it again")
	}
	b.file(skill, linked[skill]) // as we left it, so that unlinking can take it away
	for _, a := range []string{"codex", "gemini"} {
		b.ok("unlink", a, "--yes")
	}
	b.same(before, "after unlinking")
}

func TestAnUpdateAddsTheHookEvenAfterBeingToldItIsMissing(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "gemini", "--yes")
	b.beforeNewHook()
	b.run("check", "gemini") // notices, and says the settings are incomplete
	b.ok("setup")
	if s := b.snapshot()[".gemini/settings.json"]; strings.Count(s, ourNewHook) != 1 {
		t.Fatalf("still without it:\n%s", s)
	}
}

func TestAnUpdateLeavesSettingsItCannotRead(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "gemini", "--yes")
	b.beforeNewHook()
	broken := b.snapshot()[".gemini/settings.json"] + "// the user's own note\n"
	b.file(".gemini/settings.json", broken)
	b.ok("setup") // and doesn't fail over it
	if s := b.snapshot()[".gemini/settings.json"]; s != broken {
		t.Fatalf("it was changed:\n%s", s)
	}
}
