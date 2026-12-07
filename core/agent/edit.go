package agent

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"

	"github.com/zriyox/memrc/internal/confedit"
	"github.com/zriyox/memrc/internal/run"
)

// Kinds of edits.
const (
	kindHook  = "hook"  // add a hook; key is the event
	kindHooks = "hooks" // add a named set of hooks; key is the name
	kindJSON  = "json"  // set a top-level JSON key
	kindTOML  = "toml"  // set a TOML switch; key is table.key
	kindFile  = "file"  // create a whole file
	kindNote  = "note"  // add a few lines to a file that's otherwise the user's
)

// edit is one thing to change in one file.
type edit struct {
	file, kind, key string
	value           string
	hook            *handler
}

type handler struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"` // without a shell, where that's possible
	Timeout int      `json:"timeout"`
	Limit   *int     `json:"additionalContextLimit,omitempty"`
}

type group struct {
	Hooks []handler `json:"hooks"`
}

// hookCommand is how an agent's shell can run one of our hooks.
func hookCommand(program, hook, agent string) string {
	if runtime.GOOS == "windows" {
		program = run.Plain(program)
		switch {
		case !strings.Contains(program, " "):
		case agent == "gemini": // PowerShell
			program = `& "` + program + `"`
		default: // cmd
			program = `"` + program + `"`
		}
		return program + " hook " + hook + " --agent " + agent
	}
	if strings.ContainsAny(program, " '\"$`\\") {
		program = "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
	}
	return program + " hook " + hook + " --agent " + agent
}

// after is what the edit leaves behind, as stored for later.
func (e edit) after() string {
	if e.kind == kindHook {
		return e.hook.Command
	}
	return e.value
}

// apply makes the edit. before is what was there, nil for nothing. When the
// edit is already in place, out equals src.
func (e edit) apply(src []byte) (out []byte, before *string, err error) {
	switch e.kind {
	case kindTOML:
		t, err := confedit.ParseTOML(src)
		if err != nil {
			return nil, nil, err
		}
		table, key, _ := strings.Cut(e.key, ".")
		old, err := t.Flag(table, key)
		if err != nil {
			return nil, nil, err
		}
		if old != "" {
			before = &old
		}
		if old != e.value {
			if err := t.SetFlag(table, key, e.value); err != nil {
				return nil, nil, err
			}
		}
		return t.Bytes(), before, nil
	case kindFile:
		if src != nil {
			old := string(src)
			before = &old
		}
		return []byte(e.value), before, nil
	case kindNote:
		if src != nil {
			before = new(string)
		}
		return confedit.PutNote(src, e.value), before, nil
	}
	return e.applyJSON(src)
}

func (e edit) applyJSON(src []byte) (out []byte, before *string, err error) {
	j, err := confedit.ParseJSON(src)
	if err != nil {
		return nil, nil, err
	}
	if e.kind != kindHook {
		if raw, ok := j.Get(e.key); ok {
			old := string(raw)
			before = &old
		}
		if before == nil || !sameJSON(*before, e.value) {
			err = j.Set(json.RawMessage(e.value), e.key)
		}
		return j.Bytes(), before, err
	}
	i, _, err := findHook(j, e.key, e.hook.Command)
	if err != nil {
		return nil, nil, err
	}
	if i < 0 {
		// Always last: Codex ties its approval of a hook to the hook's position,
		// so anything we pushed down would stop working.
		err = j.Append(group{[]handler{*e.hook}}, "hooks", e.key)
	}
	return j.Bytes(), nil, err
}

// sameJSON compares two values, however they're laid out.
func sameJSON(a, b string) bool {
	var x, y bytes.Buffer
	return json.Compact(&x, []byte(a)) == nil && json.Compact(&y, []byte(b)) == nil && x.String() == y.String()
}

// findHook looks for the group holding a command. alone says whether that
// command is all the group has.
func findHook(j *confedit.JSON, event, command string) (at int, alone bool, err error) {
	if hooks, ok := j.Get("hooks"); ok && hooks[0] != '{' {
		return -1, false, confedit.ErrUnreadable
	}
	items, err := j.Items("hooks", event)
	if err != nil {
		return -1, false, err
	}
	for i, raw := range items {
		var g struct {
			Hooks []struct{ Command string }
		}
		if json.Unmarshal(raw, &g) != nil {
			continue
		}
		for _, h := range g.Hooks {
			if h.Command == command {
				return i, len(g.Hooks) == 1, nil
			}
		}
	}
	return -1, false, nil
}

// undo takes back one recorded change, as long as it's still there. Whatever
// the user changed since stays.
func (c change) undo(src []byte, keepSlot bool) ([]byte, error) {
	switch c.kind {
	case kindFile:
		if string(src) != c.after {
			return src, nil
		}
		if c.before == nil {
			return nil, nil
		}
		return []byte(*c.before), nil
	case kindNote:
		rest := confedit.DropNote(src)
		if c.before == nil && len(bytes.TrimSpace(rest)) == 0 {
			return nil, nil // it was only there for us
		}
		return rest, nil
	case kindTOML:
		t, err := confedit.ParseTOML(src)
		if err != nil {
			return nil, err
		}
		table, key, _ := strings.Cut(c.key, ".")
		if now, err := t.Flag(table, key); err != nil || now != c.after {
			return src, err
		}
		if c.before == nil {
			err = t.UnsetFlag(table, key)
		} else {
			err = t.SetFlag(table, key, *c.before)
		}
		return t.Bytes(), err
	}
	j, err := confedit.ParseJSON(src)
	if err != nil {
		return nil, err
	}
	if c.kind != kindHook {
		if now, ok := j.Get(c.key); !ok || !sameJSON(string(now), c.after) {
			return src, nil
		}
		if c.before == nil {
			err = j.Unset(c.key)
		} else {
			err = j.Set(json.RawMessage(*c.before), c.key)
		}
		return j.Bytes(), err
	}
	err = removeHook(j, c.key, c.after, keepSlot)
	return j.Bytes(), err
}

func removeHook(j *confedit.JSON, event, command string, keepSlot bool) error {
	at, alone, err := findHook(j, event, command)
	if err != nil || at < 0 {
		return err
	}
	items, _ := j.Items("hooks", event)
	switch {
	case !alone:
		return dropHandler(j, items[at], at, event, command)
	case keepSlot && at < len(items)-1:
		// Something came after us. Taking our group out would move it up and
		// cost it its approval, so leave an empty one.
		return j.ReplaceItem(at, map[string]any{"hooks": []any{}}, "hooks", event)
	}
	return j.RemoveItem(at, "hooks", event)
}

// dropHandler takes our command out of a group someone else added to.
func dropHandler(j *confedit.JSON, raw json.RawMessage, at int, event, command string) error {
	var g map[string]json.RawMessage
	var handlers, keep []json.RawMessage
	if err := json.Unmarshal(raw, &g); err != nil {
		return err
	}
	if err := json.Unmarshal(g["hooks"], &handlers); err != nil {
		return err
	}
	for _, h := range handlers {
		var x struct{ Command string }
		if json.Unmarshal(h, &x) != nil || x.Command != command {
			keep = append(keep, h)
		}
	}
	rest, err := json.Marshal(keep)
	if err != nil {
		return err
	}
	g["hooks"] = rest
	return j.ReplaceItem(at, g, "hooks", event)
}
