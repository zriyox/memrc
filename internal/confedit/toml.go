package confedit

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	tomlHeader = regexp.MustCompile(`^\s*\[\s*([^\[\]]+?)\s*\]\s*(?:#.*)?$`)
	tomlArray  = regexp.MustCompile(`^\s*\[\[`)
	tomlFlag   = regexp.MustCompile(`^(\s*)([A-Za-z0-9_-]+)(\s*=\s*)(true|false)(\s*(?:#.*)?)$`)
	tomlKey    = regexp.MustCompile(`^\s*("?)([A-Za-z0-9_-]+)("?)\s*[=.]`)
)

// TOML is a TOML file being edited. It only understands on/off switches inside
// plain [tables], which is all memrc needs to change.
type TOML struct {
	lines []string // each with its line ending
	nl    string
}

// ParseTOML reads a file.
func ParseTOML(src []byte) (*TOML, error) {
	t := &TOML{lines: strings.SplitAfter(string(src), "\n"), nl: "\n"}
	if strings.Contains(string(src), "\r\n") {
		t.nl = "\r\n"
	}
	if last := len(t.lines) - 1; t.lines[last] == "" {
		t.lines = t.lines[:last]
	}
	return t, nil
}

// Bytes is the file as it is now.
func (t *TOML) Bytes() []byte { return []byte(strings.Join(t.lines, "")) }

// Flag reads a switch. It returns "true", "false", or "" if it isn't there.
func (t *TOML) Flag(table, key string) (string, error) {
	_, _, at, err := t.locate(table, key)
	if err != nil || at < 0 {
		return "", err
	}
	return tomlFlag.FindStringSubmatch(t.bare(at))[4], nil
}

// SetFlag turns a switch on or off, adding it if it isn't there.
func (t *TOML) SetFlag(table, key, value string) error {
	from, to, at, err := t.locate(table, key)
	if err != nil {
		return err
	}
	switch {
	case at >= 0:
		m := tomlFlag.FindStringSubmatch(t.bare(at))
		t.lines[at] = m[1] + m[2] + m[3] + value + m[5] + t.ending(at)
	case from >= 0:
		// After the last real line of the table, so blank lines between tables
		// stay where they are.
		for to > from+1 && strings.TrimSpace(t.lines[to-1]) == "" {
			to--
		}
		t.insert(to, key+" = "+value)
	default:
		t.insert(len(t.lines), "", "["+table+"]", key+" = "+value)
	}
	return nil
}

// UnsetFlag removes a switch, and its table if nothing else is in it.
func (t *TOML) UnsetFlag(table, key string) error {
	from, to, at, err := t.locate(table, key)
	if err != nil || at < 0 {
		return err
	}
	t.lines = append(t.lines[:at], t.lines[at+1:]...)
	to--
	for _, line := range t.lines[from+1 : to] {
		if strings.TrimSpace(line) != "" {
			return nil
		}
	}
	if from > 0 && strings.TrimSpace(t.lines[from-1]) == "" {
		from--
	}
	t.lines = append(t.lines[:from], t.lines[to:]...)
	return nil
}

// locate finds a table's lines [from, to) and the line its key is on. Missing
// ones are -1.
func (t *TOML) locate(table, key string) (from, to, at int, err error) {
	from, to, at = -1, -1, -1
	odd := func(what string) error { return fmt.Errorf("%w (%s)", ErrUnreadable, what) }
	current, inText := "", ""
	for i := range t.lines {
		line := t.bare(i)
		if inText != "" || opensText(line) != "" {
			if inText == "" {
				inText = opensText(line)
			} else if strings.Contains(line, inText) {
				inText = ""
			}
			continue
		}
		if tomlArray.MatchString(line) || tomlHeader.MatchString(line) {
			if current == table && to < 0 {
				to = i
			}
			current = "[[" // an array of tables, which is never ours
			if m := tomlHeader.FindStringSubmatch(line); m != nil {
				current = m[1]
			}
			if current == table {
				if from >= 0 {
					return 0, 0, 0, odd("[" + table + "] appears twice")
				}
				from = i
			}
			continue
		}
		m := tomlKey.FindStringSubmatch(line)
		switch {
		case m == nil:
		case current == "" && m[2] == table:
			return 0, 0, 0, odd(table + " isn't written as a [table]")
		case current == table && m[2] == key:
			if at >= 0 || !tomlFlag.MatchString(line) {
				return 0, 0, 0, odd(table + "." + key + " isn't a plain true or false")
			}
			at = i
		}
	}
	if inText != "" {
		return 0, 0, 0, odd("a long string never ends")
	}
	if from >= 0 && to < 0 {
		to = len(t.lines)
	}
	return from, to, at, nil
}

// opensText returns the quotes of a multi-line string that starts on this line
// and doesn't end on it.
func opensText(line string) string {
	for _, q := range []string{`"""`, `'''`} {
		if strings.Count(line, q) == 1 {
			return q
		}
	}
	return ""
}

func (t *TOML) bare(i int) string { return strings.TrimRight(t.lines[i], "\r\n") }

func (t *TOML) ending(i int) string { return t.lines[i][len(t.bare(i)):] }

func (t *TOML) insert(at int, lines ...string) {
	if at > 0 && t.ending(at-1) == "" {
		t.lines[at-1] += t.nl
	}
	var add []string
	for _, l := range lines {
		add = append(add, l+t.nl)
	}
	t.lines = append(t.lines[:at:at], append(add, t.lines[at:]...)...)
}
