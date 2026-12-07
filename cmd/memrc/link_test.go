package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const codexConfig = `model = "x"

[features]
hooks = true
memories = true

[memories]
generate_memories = true # comment
use_memories = true

[projects."/a"]
trust_level = "trusted"
`

const codexHooks = `{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [{"type": "command", "command": "other-tool start"}]
      }
    ]
  }
}
`

const claudeSettings = `{
  "model": "opus",
  "hooks": {
    "UserPromptSubmit": [
      {"matcher": "*", "hooks": [{"type": "command", "command": "other-tool prompt"}]}
    ]
  },
  "permissions": {"allow": ["Bash(ls:*)"]}
}
`

const geminiHooks = `{
  "linter": {"PostToolUse": [{"matcher": "run_command", "hooks": [{"command": "lint"}]}]}
}
`

// agentBox is a box with Codex, Claude and Gemini on it.
func agentBox(t *testing.T) *box {
	t.Helper()
	b := newBox(t)
	b.file(".codex/config.toml", codexConfig)
	b.file(".codex/hooks.json", codexHooks)
	b.file(".claude/settings.json", claudeSettings)
	b.file(".claude/projects/-x/memory/a.md", "---\nname: a\ndescription: a thing\n---\nbody\n")
	b.file(".claude/CLAUDE.md", "# My rules\n\nBe brief.")
	b.file(".gemini/antigravity-cli/settings.json", "{}\n")
	b.file(".gemini/config/hooks.json", geminiHooks)
	b.file(".gemini/GEMINI.md", "Be brief.\n")
	b.file(".gemini/settings.json", claudeSettings)
	b.ok("setup")
	return b
}

// snapshot is every file under the agents' folders.
func (b *box) snapshot() map[string]string {
	b.t.Helper()
	all := map[string]string{}
	for _, dir := range []string{".codex", ".claude", ".gemini"} {
		filepath.Walk(filepath.Join(b.home, dir), func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Mode().IsRegular() {
				body, _ := os.ReadFile(path)
				all[strings.TrimPrefix(path, b.home+"/")] = string(body)
			}
			return nil
		})
	}
	return all
}

func (b *box) same(want map[string]string, when string) {
	b.t.Helper()
	got := b.snapshot()
	for path, body := range want {
		if got[path] != body {
			b.t.Errorf("%s, %s is\n%s\nwant\n%s", when, path, got[path], body)
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			b.t.Errorf("%s, %s is left over", when, path)
		}
	}
}

func (b *box) read(path string) string {
	b.t.Helper()
	body, err := os.ReadFile(filepath.Join(b.home, path))
	if err != nil {
		b.t.Fatal(err)
	}
	return string(body)
}

func TestLinkAndUnlinkLeaveNoTrace(t *testing.T) {
	for _, agent := range []string{"codex", "claude", "gemini"} {
		b := agentBox(t)
		before := b.snapshot()
		if out := b.ok("link", agent, "--dry-run"); !strings.Contains(out, "hook") {
			t.Fatal(out)
		}
		b.same(before, "after a dry run")
		b.ok("link", agent, "--yes")
		after := b.snapshot()
		want := map[string][][2]string{
			"codex":  {{".codex/hooks.json", "hook session-start --agent codex"}, {".codex/hooks.json", `"additionalContextLimit": 0`}, {".codex/hooks.json", "other-tool start"}, {".codex/config.toml", "generate_memories = false # comment"}, {".codex/config.toml", "\nmemories = false"}, {".codex/skills/memrc/SKILL.md", "name: memrc"}, {".codex/AGENTS.md", "Your memory is memrc"}},
			"claude": {{".claude/settings.json", "hook prompt --agent claude"}, {".claude/settings.json", `"autoMemoryEnabled": false`}, {".claude/settings.json", "other-tool prompt"}, {".claude/skills/memrc/SKILL.md", "name: memrc"}, {".claude/CLAUDE.md", "Be brief.\n\n<!-- memrc -->\n## Memory"}},
			"gemini": {{".gemini/config/hooks.json", `"linter"`}, {".gemini/config/hooks.json", "hook session-start --agent gemini --steps"}, {".gemini/settings.json", "hook prompt --agent gemini"}, {".gemini/settings.json", "other-tool prompt"}, {".gemini/config/skills/memrc/SKILL.md", "name: memrc"}, {".gemini/GEMINI.md", "Your memory is memrc"}},
		}
		for _, w := range want[agent] {
			if !strings.Contains(after[w[0]], w[1]) {
				t.Errorf("%s is missing %q:\n%s", w[0], w[1], after[w[0]])
			}
		}
		b.ok("link", agent, "--yes") // doing it twice is fine
		b.ok("unlink", agent, "--yes")
		b.same(before, "after unlinking "+agent)
		b.ok("unlink", agent, "--yes")
	}
}

func TestUnlinkKeepsWhatTheUserChanged(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "codex", "--yes")
	b.ok("link", "claude", "--yes")
	edit := func(path, from, to string) {
		t.Helper()
		body := b.read(path)
		if !strings.Contains(body, from) {
			t.Fatalf("%s has no %q", path, from)
		}
		b.file(path, strings.Replace(body, from, to, 1))
	}
	edit(".codex/config.toml", `model = "x"`, `model = "y"`)
	edit(".codex/config.toml", "use_memories = false", "use_memories = true")
	edit(".claude/settings.json", `"opus"`, `"haiku"`)
	edit(".claude/settings.json", `"autoDreamEnabled": false`, `"autoDreamEnabled": true`)
	edit(".codex/skills/memrc/SKILL.md", "## Keys", "## My own notes")
	b.ok("unlink", "codex", "--yes")
	b.ok("unlink", "claude", "--yes")
	config := b.read(".codex/config.toml")
	if want := strings.Replace(codexConfig, `"x"`, `"y"`, 1); config != want {
		t.Errorf("config.toml is\n%s", config)
	}
	settings := b.read(".claude/settings.json")
	for _, want := range []string{`"haiku"`, `"autoDreamEnabled": true`, "other-tool prompt"} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings.json lost %s:\n%s", want, settings)
		}
	}
	if strings.Contains(settings, "memrc") || strings.Contains(settings, "autoMemoryEnabled") {
		t.Errorf("settings.json still has our part:\n%s", settings)
	}
	if !strings.Contains(b.read(".codex/skills/memrc/SKILL.md"), "My own notes") {
		t.Error("threw away an edited skill")
	}
}

func TestUnlinkDoesNotMoveHooksAfterOurs(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "codex", "--yes")
	var h struct {
		Hooks map[string][]any `json:"hooks"`
	}
	json.Unmarshal([]byte(b.read(".codex/hooks.json")), &h)
	h.Hooks["SessionStart"] = append(h.Hooks["SessionStart"], map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "later-tool"}}})
	body, _ := json.Marshal(h)
	b.file(".codex/hooks.json", string(body))
	b.ok("unlink", "codex", "--yes")
	json.Unmarshal([]byte(b.read(".codex/hooks.json")), &h)
	groups, _ := json.Marshal(h.Hooks["SessionStart"])
	if len(h.Hooks["SessionStart"]) != 3 || strings.Contains(string(groups), "memrc") || !strings.Contains(string(groups), "later-tool") {
		t.Fatalf("%s", groups)
	}
}

func TestLinkRefusesWhatItCannotRead(t *testing.T) {
	for name, breakIt := range map[string]func(b *box) string{
		"broken JSON":  func(b *box) string { b.file(".claude/settings.json", "{ nope"); return "claude" },
		"repeated key": func(b *box) string { b.file(".claude/settings.json", `{"hooks":{},"hooks":{}}`); return "claude" },
		"repeated table": func(b *box) string {
			b.file(".codex/config.toml", codexConfig+"\n[features]\nx = true\n")
			return "codex"
		},
		"read-only": func(b *box) string {
			os.Chmod(filepath.Join(b.home, ".codex/config.toml"), 0o444)
			return "codex"
		},
	} {
		b := agentBox(t)
		agent := breakIt(b)
		before := b.snapshot()
		out, code := b.run("link", agent, "--yes")
		if code == 0 {
			t.Errorf("%s: went ahead\n%s", name, out)
		}
		t.Logf("%s: %s", name, strings.TrimSpace(out[strings.LastIndex(strings.TrimSpace(out), "\n")+1:]))
		b.same(before, name)
	}
}

func TestLinkFollowsSymlinks(t *testing.T) {
	b := agentBox(t)
	real := filepath.Join(b.home, "dotfiles/settings.json")
	b.file("dotfiles/settings.json", claudeSettings)
	link := filepath.Join(b.home, ".claude/settings.json")
	os.Remove(link)
	os.Symlink(real, link)
	b.ok("link", "claude", "--yes")
	if to, _ := os.Readlink(link); to != real || !strings.Contains(b.read("dotfiles/settings.json"), "memrc") {
		t.Fatal("the link was replaced")
	}
	b.ok("unlink", "claude", "--yes")
	if to, _ := os.Readlink(link); to != real || b.read("dotfiles/settings.json") != claudeSettings {
		t.Fatal("not restored through the link")
	}
}

func TestLinkKilledHalfway(t *testing.T) {
	for _, agent := range []string{"codex", "claude"} {
		b := agentBox(t)
		before := b.snapshot()
		for i := range 20 {
			c := b.cmd("link", agent, "--yes")
			c.Start()
			time.Sleep(time.Duration(rand.IntN(20000)) * time.Microsecond)
			c.Process.Kill()
			c.Wait()
			for path, body := range b.snapshot() {
				if strings.HasSuffix(path, ".json") && !json.Valid([]byte(body)) {
					t.Fatalf("round %d left half a file: %s", i, path)
				}
			}
			if i%2 == 0 {
				b.ok("link", agent, "--yes")
			}
			b.ok("unlink", agent, "--yes")
			got := b.snapshot()
			for path := range got { // a killed process can't clean up its own temporary files
				if strings.Contains(path, "/.memrc-") {
					os.Remove(filepath.Join(b.home, path))
				}
			}
			b.same(before, fmt.Sprintf("round %d of %s", i, agent))
		}
	}
}

func TestOverwrittenSettingsAreNoticed(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "claude", "--yes")
	if out := b.ok("check", "claude"); strings.Contains(out, "✗") {
		t.Fatal(out)
	}
	b.file(".claude/settings.json", claudeSettings)
	if out, code := b.run("check", "claude"); code == 0 || !strings.Contains(out, "✗ settings") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	b.ok("link", "claude", "--yes")
	b.ok("check", "claude")
	b.ok("unlink", "claude", "--yes")
	if got := b.read(".claude/settings.json"); got != claudeSettings {
		t.Fatal(got)
	}
}

func TestCodexWaitsForApproval(t *testing.T) {
	b := agentBox(t)
	program := filepath.Join(b.home, ".memrc/bin/memrc")
	fake := func(status string) {
		b.file("fakebin/codex", "#!/bin/sh\nread a\nread b\nread c\n"+
			`echo '{"id":1,"result":{}}'`+"\n"+
			`echo '{"id":2,"result":{"data":[{"hooks":[{"command":"`+program+` hook session-start --agent codex","trustStatus":"`+status+`"},{"command":"`+program+` hook prompt --agent codex","trustStatus":"`+status+`"}]}]}}'`+"\n")
		os.Chmod(filepath.Join(b.home, "fakebin/codex"), 0o755)
	}
	b.extraEnv = []string{"PATH=" + filepath.Join(b.home, "fakebin") + ":/usr/bin:/bin"}
	fake("untrusted")
	b.ok("link", "codex", "--yes")
	if out, code := b.run("check", "codex"); code == 0 || !strings.Contains(out, "✗ hooks approved") || !strings.Contains(out, "✓ settings") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	fake("trusted")
	if out := b.ok("check", "codex"); !strings.Contains(out, "✓ hooks approved") {
		t.Fatal(out)
	}
}

func TestImportingWhatCodexRemembered(t *testing.T) {
	b := agentBox(t)
	key := "sk-" + strings.Repeat("a1", 12)
	b.file(".codex/memories/MEMORY.md", "# Task Group: first thing\n\nscope: s\napplies_to: cwd="+b.dir+"; reuse_rule=x\n\n## Task 1\nkey "+key+"\n\n# Task Group: second thing "+strings.Repeat("long ", 30)+"\n\nno folder\n")
	b.file(".codex/memories/memory_summary.md", "## User Profile\nx\n\n## User preferences\nUser likes:\n- short answers\n- tables\n\n## General Tips\n- not this\n")
	if out := b.ok("link", "codex", "--yes"); !strings.Contains(out, "Brought in 4 things") {
		t.Fatal(out)
	}
	if out := b.ok("link", "codex", "--yes"); strings.Contains(out, "Brought in") {
		t.Fatal(out)
	}
	all := b.list()
	n := 0
	for _, v := range all {
		if v.Agent != "codex" {
			continue
		}
		n++
		if strings.Contains(v.Body, key) {
			t.Error("brought a key along")
		}
		if want := map[bool]string{true: "app", false: ""}[v.Title == "first thing"]; v.Project != want {
			t.Errorf("%q is in %q", v.Title, v.Project)
		}
	}
	if n != 4 {
		t.Fatalf("%d of %d", n, len(all))
	}
	var events []logLine
	json.Unmarshal([]byte(b.ok("log", "--json")), &events)
	for _, e := range events {
		if e.Kind == "import" && e.Actor == "codex" {
			b.ok("undo", fmt.Sprint(e.ID))
		}
	}
	for _, v := range b.list() {
		if v.Agent == "codex" {
			t.Errorf("%q is still there", v.Title)
		}
	}
}

func TestUnlinkingClaudeGivesItWhatIsNew(t *testing.T) {
	b := agentBox(t)
	folder := ".claude/projects/" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, b.dir) + "/memory"
	b.file(folder+"/old.md", "---\nname: old\ndescription: old\n---\nold body\n")
	b.file(folder+"/MEMORY.md", "# Notes\n\n- [Old](old.md) — hook\n")
	b.file(".codex/memories/MEMORY.md", "# Task Group: Codex knew this\n\napplies_to: cwd="+b.dir+"; x\n")
	b.ok("add", "--title", "from before Claude was taken over")
	b.ok("link", "codex", "--yes")
	before := b.snapshot()
	b.ok("link", "claude", "--yes")
	for i := range 3 {
		b.ok("add", "--new", "--title", fmt.Sprintf("new %d", i), "--body", "the body")
	}
	b.ok("add", "--title", "global ones stay", "--global")
	b.ok("unlink", "claude", "--yes")
	after := b.snapshot()
	added := 0
	for path, body := range after {
		if _, had := before[path]; had {
			continue
		}
		added++
		if !strings.HasPrefix(path, folder) || !strings.Contains(body, "the body") {
			t.Errorf("unexpected %s:\n%s", path, body)
		}
	}
	for path, body := range before {
		if !strings.HasSuffix(path, "MEMORY.md") && after[path] != body {
			t.Errorf("%s changed", path)
		}
	}
	index := after[folder+"/MEMORY.md"]
	if added != 3 || strings.Count(index, "\n") != 6 || !strings.HasPrefix(index, "# Notes\n\n- [new") || !strings.HasSuffix(index, "- [Old](old.md) — hook\n") {
		t.Errorf("%d added, index:\n%s", added, index)
	}
	n := len(b.list())
	b.ok("list")
	if again := len(b.list()); again != n {
		t.Errorf("reading them back made %d into %d", n, again)
	}
}

func TestUnlinkOnlyTakesOurLinesOut(t *testing.T) {
	b := agentBox(t)
	b.ok("link", "claude", "--yes")
	b.file(".claude/CLAUDE.md", strings.Replace(b.read(".claude/CLAUDE.md"), "Be brief.", "Be very brief.", 1)+"\nMore rules.\n")
	if out := b.ok("check", "claude"); !strings.Contains(out, "✓ settings") {
		t.Error(out)
	}
	b.ok("unlink", "claude", "--yes")
	if got := b.read(".claude/CLAUDE.md"); got != "# My rules\n\nBe very brief.\n\nMore rules.\n" {
		t.Errorf("left %q", got)
	}
}

func TestOneNoteForFilesLinkedToEachOther(t *testing.T) {
	b := agentBox(t)
	b.file("other/projects/-y/memory/b.md", "---\nname: b\ndescription: b\n---\nb\n")
	b.file("other/settings.json", "{}\n")
	if err := os.Symlink(filepath.Join(b.home, ".claude/CLAUDE.md"), filepath.Join(b.home, "other/CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	b.ok("setup", "--claude-dir", filepath.Join(b.home, "other"))
	b.ok("link", "claude", "--yes")
	if n := strings.Count(b.read(".claude/CLAUDE.md"), "<!-- memrc -->"); n != 1 {
		t.Errorf("%d notes", n)
	}
	b.ok("unlink", "claude", "--yes")
	if got := b.read("other/CLAUDE.md"); got != "# My rules\n\nBe brief." {
		t.Errorf("left %q", got)
	}
}

func TestGeminiHooksAnswerInSteps(t *testing.T) {
	b := agentBox(t)
	b.ok("add", "--title", "use pnpm")
	out, code, _ := b.hook(`{"cwd":"","workspacePaths":["`+b.dir+`"],"conversationId":"c"}`, "session-start", "--agent", "gemini", "--steps")
	var answer struct {
		InjectSteps []struct {
			SystemMessage struct{ SystemMessage string }
		}
	}
	if json.Unmarshal([]byte(out), &answer) != nil || code != 0 || len(answer.InjectSteps) != 1 || !strings.Contains(answer.InjectSteps[0].SystemMessage.SystemMessage, "use pnpm") {
		t.Fatalf("exit %d: %s", code, out)
	}
	prompt := `{"cwd":"` + b.dir + `","conversationId":"c","lastUserInput":"my key is sk-` + strings.Repeat("aB3x", 9) + `"}`
	if out, _, _ = b.hook(prompt, "prompt", "--agent", "gemini", "--steps"); !strings.Contains(out, "looks like a key") {
		t.Fatal(out)
	}
	if out, _, _ = b.hook(prompt, "prompt", "--agent", "gemini", "--steps"); out != "" {
		t.Errorf("said it twice: %s", out)
	}
}
