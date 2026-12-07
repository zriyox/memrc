package confedit

import "strings"

// What marks our lines in a file that's otherwise the user's.
const (
	noteStart = "<!-- memrc -->"
	noteEnd   = "<!-- /memrc -->"
)

// PutNote adds a note to the end of a Markdown file, or updates the one that's
// there.
func PutNote(src []byte, note string) []byte {
	s := string(src)
	block := noteStart + "\n" + strings.TrimSpace(note) + "\n" + noteEnd
	if from, to := findNote(s); from >= 0 {
		return []byte(s[:from] + block + s[to:])
	}
	if s != "" {
		s = strings.TrimSuffix(s, "\n") + "\n\n"
	}
	return []byte(s + block + "\n")
}

// DropNote takes it out again.
func DropNote(src []byte) []byte {
	s := string(src)
	from, to := findNote(s)
	if from < 0 {
		return src
	}
	before, after := s[:from], strings.TrimPrefix(s[to:], "\n")
	if strings.HasSuffix(before, "\n\n") {
		before = before[:len(before)-1]
	}
	return []byte(before + after)
}

func findNote(s string) (from, to int) {
	from = strings.Index(s, noteStart)
	if from < 0 {
		return -1, -1
	}
	n := strings.Index(s[from:], noteEnd)
	if n < 0 {
		return -1, -1
	}
	return from, from + n + len(noteEnd)
}
