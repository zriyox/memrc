package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/claudefs"
	"github.com/zriyox/memrc/skills"
)

type claude struct{ memories *memory.Service }

func (claude) ID() string   { return "claude" }
func (claude) Name() string { return "Claude Code" }

func (c claude) Dirs(ctx context.Context) ([]string, error) {
	saved, err := c.memories.ClaudeDirs(ctx)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, dir := range claudefs.Find(saved) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	if dir := claudefs.Fresh(); len(dirs) == 0 && dir != "" {
		dirs = append(dirs, dir)
	}
	return dirs, nil
}

func (claude) edits(dir, program string) []edit {
	settings := filepath.Join(dir, "settings.json")
	return []edit{
		{file: settings, kind: kindJSON, key: "autoMemoryEnabled", value: "false"},
		{file: settings, kind: kindJSON, key: "autoDreamEnabled", value: "false"},
		{file: settings, kind: kindHook, key: "SessionStart", hook: claudeHook(program, "session-start")},
		{file: settings, kind: kindHook, key: "UserPromptSubmit", hook: claudeHook(program, "prompt")},
		{file: filepath.Join(dir, "skills", "memrc", "SKILL.md"), kind: kindFile, key: "skill", value: skills.Memrc},
		{file: filepath.Join(dir, "CLAUDE.md"), kind: kindNote, key: "note", value: skills.Note},
	}
}

// claudeHook is a hook of ours. On Windows Claude may use either of two shells,
// so there it's told to use none.
func claudeHook(program, hook string) *handler {
	h := &handler{Type: "command", Command: hookCommand(program, hook, "claude"), Timeout: 5}
	if runtime.GOOS == "windows" {
		h.Command, h.Args = program, []string{"hook", hook, "--agent", "claude"}
	}
	return h
}
