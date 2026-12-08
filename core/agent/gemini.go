package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/skills"
)

// gemini is Antigravity, and Gemini CLI, which came before it and lives on for
// people with an API key. They share a folder. Neither has a memory of its own
// that would have to be turned off.
type gemini struct{}

func (gemini) ID() string   { return "gemini" }
func (gemini) Name() string { return "Gemini" }

func (gemini) Dirs(context.Context) ([]string, error) {
	dir := filepath.Join(home.User(), ".gemini")
	for _, name := range []string{"antigravity-cli", "antigravity", "antigravity-ide", "config", geminiSettings} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return []string{dir}, nil
		}
	}
	return nil, nil
}

// geminiSettings is only there if Gemini CLI is.
const geminiSettings = "settings.json"

func (gemini) edits(dir, program string) []edit {
	all := []edit{
		{file: filepath.Join(dir, "config", "hooks.json"), kind: kindHooks, key: "memrc", value: geminiHooks(program)},
		{file: filepath.Join(dir, "config", "skills", "memrc", "SKILL.md"), kind: kindFile, key: "skill", value: skills.Memrc},
		{file: filepath.Join(dir, "GEMINI.md"), kind: kindNote, key: "note", value: skills.Note},
	}
	settings := filepath.Join(dir, geminiSettings)
	if _, err := os.Stat(settings); err != nil {
		return all
	}
	const timeout = 5000 // it counts in milliseconds
	return append(all,
		edit{file: settings, kind: kindHook, key: "SessionStart", hook: &handler{
			Type: "command", Command: hookCommand(program, "session-start", "gemini"), Timeout: timeout,
		}},
		edit{file: settings, kind: kindHook, key: "BeforeAgent", hook: &handler{
			Type: "command", Command: hookCommand(program, "prompt", "gemini"), Timeout: timeout,
		}},
		// Gemini CLI says nothing after it made a conversation shorter, only before.
		edit{file: settings, kind: kindHook, key: "PreCompress", hook: &handler{
			Type: "command", Command: hookCommand(program, "pre-compress", "gemini"), Timeout: timeout,
		}},
		edit{file: filepath.Join(dir, "skills", "memrc", "SKILL.md"), kind: kindFile, key: "skill", value: skills.Memrc})
}

// geminiHooks is our entry in hooks.json. Unlike the others', its hooks have to
// answer in steps.
func geminiHooks(program string) string {
	run := func(hook string) []handler {
		return []handler{{Type: "command", Command: hookCommand(program, hook, "gemini") + " --steps", Timeout: 5}}
	}
	raw, err := json.Marshal(map[string][]handler{"SessionStart": run("session-start"), "PreInvocation": run("prompt")})
	if err != nil {
		panic(err) // it's only strings
	}
	return string(raw)
}
