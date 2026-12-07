package agent

import (
	"context"
	"os"
	"path/filepath"

	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/skills"
)

type codex struct{}

func (codex) ID() string   { return "codex" }
func (codex) Name() string { return "Codex" }

func (codex) Dirs(context.Context) ([]string, error) {
	dir := home.Codex()
	if _, err := os.Stat(filepath.Join(dir, "config.toml")); err != nil {
		return nil, nil
	}
	return []string{dir}, nil
}

func (codex) edits(dir, program string) []edit {
	hooks, config := filepath.Join(dir, "hooks.json"), filepath.Join(dir, "config.toml")
	// Where there's an override, Codex doesn't read the other one.
	note := filepath.Join(dir, "AGENTS.override.md")
	if _, err := os.Stat(note); err != nil {
		note = filepath.Join(dir, "AGENTS.md")
	}
	return []edit{
		{file: config, kind: kindTOML, key: "features.memories", value: "false"},
		{file: config, kind: kindTOML, key: "memories.generate_memories", value: "false"},
		{file: config, kind: kindTOML, key: "memories.use_memories", value: "false"},
		// Without a limit of 0 Codex cuts off what the hook says.
		{file: hooks, kind: kindHook, key: "SessionStart", hook: &handler{
			Type: "command", Command: hookCommand(program, "session-start", "codex"), Timeout: 5, Limit: new(int)}},
		{file: hooks, kind: kindHook, key: "UserPromptSubmit", hook: &handler{
			Type: "command", Command: hookCommand(program, "prompt", "codex"), Timeout: 5, Limit: new(int)}},
		{file: filepath.Join(dir, "skills", "memrc", "SKILL.md"), kind: kindFile, key: "skill", value: skills.Memrc},
		{file: note, kind: kindNote, key: "note", value: skills.Note},
	}
}
