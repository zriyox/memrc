// Package chats reads what people typed in their old conversations.
package chats

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/zriyox/memrc/internal/zstd"
)

// File is one saved conversation.
type File struct {
	Agent string // claude or codex
	Path  string
	Size  int64
}

// Packed reports whether it's compressed, and so can only be read whole.
func (f File) Packed() bool { return strings.HasSuffix(f.Path, ".zst") }

// Message is something the user typed.
type Message struct {
	Text string
	At   time.Time
	Dir  string // where the agent was, if it's known
	End  int64  // where in the file it ends
}

// List finds saved conversations.
func List(claudeDirs []string, codexDir string) []File {
	var out []File
	add := func(agent, root string, depth int) {
		filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			if e.IsDir() {
				if depth > 0 && rel != "." && strings.Count(rel, string(filepath.Separator)) >= depth {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".jsonl") || strings.HasSuffix(path, ".jsonl.zst") {
				if info, err := e.Info(); err == nil {
					out = append(out, File{agent, path, info.Size()})
				}
			}
			return nil
		})
	}
	for _, dir := range claudeDirs {
		add("claude", filepath.Join(dir, "projects"), 1) // deeper ones are subagents, which nobody types to
	}
	add("codex", filepath.Join(codexDir, "sessions"), 0)
	add("codex", filepath.Join(codexDir, "archived_sessions"), 0)
	return out
}

// Read calls fn with each message typed after byte from. It returns how far it
// got, which is never in the middle of a line.
func Read(ctx context.Context, f File, from int64, fn func(Message) error) (int64, error) {
	in, done, err := open(f, from)
	if err != nil {
		return from, err
	}
	defer done()
	lines := bufio.NewReaderSize(in, 256<<10)
	at, dir := from, ""
	for ctx.Err() == nil {
		line, err := lines.ReadBytes('\n')
		if err == io.EOF {
			break // a last line without an end is still being written
		}
		if err != nil {
			return at, err
		}
		if d := dirOf(f.Agent, line); d != "" {
			dir = d
		}
		if m, ok := parse(f.Agent, line); ok {
			if m.Dir == "" {
				m.Dir = dir
			}
			m.End = at + int64(len(line))
			if err := fn(m); err != nil {
				return at, err
			}
		}
		at += int64(len(line))
	}
	if f.Packed() {
		at = f.Size
	}
	return at, ctx.Err()
}

func open(f File, from int64) (io.Reader, func(), error) {
	if !f.Packed() {
		in, err := os.Open(f.Path)
		if err != nil {
			return nil, nil, err
		}
		if _, err := in.Seek(from, io.SeekStart); err != nil {
			in.Close()
			return nil, nil, err
		}
		return in, func() { in.Close() }, nil
	}
	in, err := os.Open(f.Path)
	if err != nil {
		return nil, nil, err
	}
	return zstd.NewReader(bufio.NewReaderSize(in, 256<<10)), func() { in.Close() }, nil
}

func parse(agent string, line []byte) (Message, bool) {
	if agent == "codex" {
		return parseCodex(line)
	}
	return parseClaude(line)
}

// dirOf is the folder Codex says it's in. Claude says so with every message.
func dirOf(agent string, line []byte) string {
	if agent != "codex" || !bytes.Contains(line, []byte(`"cwd"`)) || !bytes.Contains(line, []byte(`"session_meta"`)) && !bytes.Contains(line, []byte(`"turn_context"`)) {
		return ""
	}
	var l struct{ Payload struct{ Cwd string } }
	if json.Unmarshal(line, &l) != nil {
		return ""
	}
	return l.Payload.Cwd
}

var (
	reminder = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	pasted   = regexp.MustCompile(`</?pasted_content[^>]*>`)
)

// typed strips what programs add to a message, and says whether a person wrote
// any of it.
func typed(s string) (string, bool) {
	s = strings.TrimSpace(pasted.ReplaceAllString(reminder.ReplaceAllString(s, ""), ""))
	for _, prefix := range []string{"<", "[Request interrupted", "This session is being continued", "Another Claude session", "Caveat:", "# AGENTS.md", "Runtime supervisor"} {
		if strings.HasPrefix(s, prefix) {
			return "", false
		}
	}
	return s, s != ""
}

func parseClaude(line []byte) (Message, bool) {
	if !bytes.Contains(line, []byte(`"type":"user"`)) {
		return Message{}, false
	}
	var l struct {
		Type          string
		IsMeta        bool
		IsSidechain   bool
		Timestamp     time.Time
		Cwd           string
		ToolUseResult json.RawMessage
		Message       struct{ Content json.RawMessage }
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "user" || l.IsMeta || l.IsSidechain || l.ToolUseResult != nil {
		return Message{}, false
	}
	var text string
	if json.Unmarshal(l.Message.Content, &text) != nil {
		var parts []struct{ Type, Text string }
		if json.Unmarshal(l.Message.Content, &parts) != nil {
			return Message{}, false
		}
		for _, p := range parts {
			switch p.Type {
			case "tool_result":
				return Message{}, false
			case "text":
				text += p.Text + "\n"
			}
		}
	}
	text, ok := typed(text)
	return Message{Text: text, At: l.Timestamp, Dir: l.Cwd}, ok
}

func parseCodex(line []byte) (Message, bool) {
	if !bytes.Contains(line, []byte(`"role":"user"`)) {
		return Message{}, false
	}
	var l struct {
		Type      string
		Timestamp time.Time
		Payload   struct {
			Type, Role string
			Content    []struct{ Type, Text string }
		}
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "response_item" || l.Payload.Type != "message" || l.Payload.Role != "user" {
		return Message{}, false
	}
	var all []string
	for _, p := range l.Payload.Content {
		if text, ok := typed(p.Text); ok && p.Type == "input_text" {
			all = append(all, text)
		}
	}
	return Message{Text: strings.Join(all, "\n"), At: l.Timestamp}, len(all) > 0
}
