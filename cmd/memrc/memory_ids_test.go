package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestReminderReferencesOnlyMatches(t *testing.T) {
	box := newBox(t)
	for index := range 25 {
		box.ok("add", "--new", "--title", fmt.Sprintf("Unrelated item %d", index))
	}
	box.ok("add", "--new", "--title", "发布通知值班群 chat_id")
	rows := box.list()
	if len(rows) != 26 {
		t.Fatal("missing unrelated memories")
	}
	for _, row := range rows {
		if row.Title == "发布通知值班群 chat_id" {
			checkMemoryIDs(t, box.told("release", "发到发布通知值班群去"), row.ID)
			return
		}
	}
	t.Fatal("missing release memory")
}

func TestTeamReminderReferencesLocalMemory(t *testing.T) {
	office := newOffice(t)
	office.join()
	office.bob.ok("add", "--title", "Personal")
	office.bob.begins("work")
	office.ann.ok("add", "--team", "--title", "Order amounts are in cents")
	message := office.bob.told("work", "continue")
	for _, row := range office.bob.list() {
		if row.Title == "Order amounts are in cents" {
			checkMemoryIDs(t, message, row.ID)
			return
		}
	}
	t.Fatal("missing shared memory")
}

func checkMemoryIDs(t *testing.T, context string, want ...string) {
	t.Helper()
	got := regexp.MustCompile(`\bm[0-9]+\b`).FindAllString(context, -1)
	if !slices.Equal(got, want) {
		t.Errorf("memory references: got %v, want %v", got, want)
	}
}

func TestInstalledInstructionsHaveNoSampleMemoryIDs(t *testing.T) {
	for _, agent := range []struct{ name, note, skill string }{
		{"codex", ".codex/AGENTS.md", ".codex/skills/memrc/SKILL.md"},
		{"claude", ".claude/CLAUDE.md", ".claude/skills/memrc/SKILL.md"},
		{"gemini", ".gemini/GEMINI.md", ".gemini/config/skills/memrc/SKILL.md"},
	} {
		t.Run(agent.name, func(t *testing.T) {
			box := agentBox(t)
			before := box.snapshot()
			box.ok("link", agent.name, "--yes")
			for _, path := range []string{agent.note, agent.skill} {
				content := box.read(path)
				if !strings.Contains(content, "memrc") {
					t.Fatalf("no instructions in %s", path)
				}
				checkMemoryIDs(t, content)
			}
			box.ok("unlink", agent.name, "--yes")
			box.same(before, agent.name)
		})
	}
}

func TestSessionStartHook(t *testing.T) {
	box := newBox(t)
	if len(box.list()) != 0 {
		t.Fatal("expected a new empty database")
	}
	for _, session := range []string{"empty", "saved"} {
		if session == "saved" {
			box.ok("add", "--title", "use pnpm")
		}
		input := `{"cwd":"` + box.dir + `","session_id":"` + session + `"}`
		out, code, _ := box.hook(input, "session-start", "--agent", "codex")
		var got struct {
			HookSpecificOutput struct{ HookEventName, AdditionalContext string }
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 {
			t.Fatalf("exit %d: %q", code, out)
		}
		hook := got.HookSpecificOutput
		if hook.HookEventName != "SessionStart" || !strings.Contains(hook.AdditionalContext, "app") {
			t.Fatalf("unexpected startup: %+v", hook)
		}
		if session == "empty" {
			checkMemoryIDs(t, hook.AdditionalContext)
		} else {
			saved := box.list()[0]
			checkMemoryIDs(t, hook.AdditionalContext, saved.ID)
			if !strings.Contains(hook.AdditionalContext, saved.ID+" "+saved.Title) {
				t.Fatal("missing saved title")
			}
		}
	}
}
