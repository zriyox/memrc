package claudefs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Doc is one memory file.
type Doc struct {
	Name        string
	Description string
	Kind        string
	Thread      string
	Body        string
	Modified    time.Time // zero if the file doesn't say
}

// ErrUnreadable means the file isn't in a shape we understand.
var ErrUnreadable = errors.New("not a memory file")

// Read parses one memory file.
func Read(path string) (Doc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	if !utf8.Valid(raw) {
		return Doc{}, fmt.Errorf("%w: %s isn't text", ErrUnreadable, filepath.Base(path))
	}
	d := Doc{Name: strings.TrimSuffix(filepath.Base(path), ".md")}
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n")
	head, body, ok := splitHead(text)
	if !ok {
		return Doc{}, fmt.Errorf("%w: %s has no header", ErrUnreadable, filepath.Base(path))
	}
	d.Body = strings.TrimSpace(body)
	for _, line := range strings.Split(head, "\n") {
		d.set(line)
	}
	return d, nil
}

// splitHead separates the "---" block at the top from the rest.
func splitHead(text string) (head, body string, ok bool) {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", "", false
	}
	head, body, ok = strings.Cut(rest, "\n---")
	if !ok {
		return "", "", false
	}
	_, body, _ = strings.Cut(body, "\n")
	return head, body, true
}

var headLine = regexp.MustCompile(`^\s*([A-Za-z_]+):\s*(.*?)\s*$`)

// set takes one header line. Claude only writes plain "key: value" pairs, some
// indented under "metadata", so a YAML parser would be more than we need.
func (d *Doc) set(line string) {
	m := headLine.FindStringSubmatch(line)
	if m == nil || m[2] == "" {
		return
	}
	value := unquote(m[2])
	switch m[1] {
	case "name":
		d.Name = value
	case "description":
		d.Description = value
	case "type":
		d.Kind = value
	case "originSessionId":
		d.Thread = value
	case "modified":
		d.Modified, _ = time.Parse(time.RFC3339, value)
	}
}

func unquote(s string) string {
	if len(s) < 2 || s[0] != s[len(s)-1] {
		return s
	}
	switch s[0] {
	case '"':
		if plain, err := strconv.Unquote(s); err == nil {
			return plain
		}
	case '\'':
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}
