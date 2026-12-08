package search

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/zriyox/memrc/internal/text"
)

// Piece is a bit of text, and whether it's what someone looked for.
type Piece struct {
	Text string `json:"text"`
	Hit  bool   `json:"hit,omitempty"`
}

// Part is something a thing consists of, like its body.
type Part struct{ Name, Text string }

// View shows why something was found.
type View struct {
	Title   []Piece  `json:"name"`
	Snippet []Piece  `json:"snippet"` // where else it was found
	In      string   `json:"in"`      // which part that is
	All     bool     `json:"all"`     // everything that was looked for is in it
	Words   []string `json:"words"`   // what was found, as it's written there

	tier int
}

const (
	snippetBefore = 16
	snippetLength = 80
	maxFound      = 40
)

// Finder looks for words in a text, the way the index does.
type Finder struct {
	tokens []string
	phrase string
}

// NewFinder looks for words.
func NewFinder(words string) Finder {
	f := Finder{phrase: strings.ToLower(text.OneLine(words))}
	var all []string
	for _, t := range text.Tokens(words) {
		if slices.Contains(all, t) || len(all) == maxWords {
			continue
		}
		all = append(all, t)
		if !filler[t] {
			f.tokens = append(f.tokens, t)
		}
	}
	if len(f.tokens) == 0 {
		f.tokens = all
	}
	return f
}

// View shows where in a thing the words are. It's false if they're nowhere.
func (f Finder) View(title string, parts ...Part) (View, bool) {
	v := View{Snippet: []Piece{}, Words: []string{}}
	seen, found := map[string]bool{}, map[string]bool{}
	note := func(s string) []mark {
		marks := f.marks([]rune(s))
		for _, m := range marks {
			seen[m.token] = true
			if word := strings.ToLower(string([]rune(s)[m.from:m.to])); !found[word] && len(v.Words) < maxFound {
				found[word] = true
				v.Words = append(v.Words, word)
			}
		}
		return marks
	}
	title = text.OneLine(title)
	v.Title = cut([]rune(title), note(title))
	if f.phrase != "" && strings.Contains(strings.ToLower(title), f.phrase) {
		v.tier = 3
	}
	best := 0
	for _, p := range parts {
		s := bare(p.Text)
		marks := note(s)
		if f.phrase != "" && strings.Contains(strings.ToLower(s), f.phrase) {
			v.tier = max(v.tier, 2)
		}
		if from, n := f.densest(marks); n > best {
			best, v.In, v.Snippet = n, p.Name, snippet([]rune(s), marks, from)
		}
	}
	if v.All = len(seen) == len(f.tokens); v.All {
		v.tier = max(v.tier, 1)
	}
	v.All = v.All || v.tier > 0
	return v, len(seen) > 0
}

// Rank is higher for what fits better.
func (v View) Rank() int { return v.tier }

var (
	lineStart = regexp.MustCompile(`(?m)^\s*(?:#{1,6}|[-*+>]|\d+\.)\s+`)
	inLine    = strings.NewReplacer("`", "", "**", "")
)

// bare is Markdown on one line, without the signs that only Markdown needs.
func bare(s string) string { return text.OneLine(inLine.Replace(lineStart.ReplaceAllString(s, ""))) }

// mark is where a token is, in characters.
type mark struct {
	from, to int
	token    string
}

func (f Finder) marks(s []rune) []mark {
	low := make([]rune, len(s))
	for i, r := range s {
		low[i] = unicode.ToLower(r)
	}
	var out []mark
	for _, t := range f.tokens {
		want := []rune(t)
		for i := range low {
			if text.Wide(want[0]) {
				if i+len(want) <= len(low) && slices.Equal(low[i:i+len(want)], want) {
					out = append(out, mark{i, i + len(want), t})
				}
				continue
			}
			if !plain(low[i]) || i > 0 && plain(low[i-1]) {
				continue // not the start of a word
			}
			end := i
			for end < len(low) && plain(low[end]) {
				end++
			}
			switch word := string(low[i:end]); {
			case strings.HasPrefix(word, t):
				out = append(out, mark{i, i + len(want), t})
			case stem(word) == stem(t):
				out = append(out, mark{i, end, t})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].from < out[j].from })
	return out
}

// plain is true for what words are made of, other than in Chinese.
func plain(r rune) bool { return !text.Wide(r) && (unicode.IsLetter(r) || unicode.IsNumber(r)) }

// stem takes the ending off an English word. The index is better at this, but
// doesn't say what it found.
func stem(word string) string {
	for _, end := range []string{"ing", "ies", "ied", "ed", "es", "ly", "s", "e", "y"} {
		if rest := strings.TrimSuffix(word, end); rest != word && len(rest) >= 3 {
			if n := len(rest); rest[n-1] == rest[n-2] {
				rest = rest[:n-1]
			}
			return rest
		}
	}
	return word
}

// densest is the mark to show: the one with the most different tokens after it.
func (f Finder) densest(marks []mark) (from, n int) {
	for i, m := range marks {
		near := map[string]bool{}
		for _, o := range marks[i:] {
			if o.to-m.from > snippetLength-snippetBefore {
				break
			}
			near[o.token] = true
		}
		if len(near) > n {
			from, n = m.from, len(near)
		}
	}
	return from, n
}

// snippet is the part of s around a mark.
func snippet(s []rune, marks []mark, at int) []Piece {
	from := max(0, at-snippetBefore)
	to := min(len(s), from+snippetLength)
	var inside []mark
	for _, m := range marks {
		if m.from < to && m.to > from {
			inside = append(inside, mark{max(m.from, from) - from, min(m.to, to) - from, m.token})
		}
	}
	out := cut(s[from:to], inside)
	if from > 0 {
		out = append([]Piece{{Text: "…"}}, out...)
	}
	if to < len(s) {
		out = append(out, Piece{Text: "…"})
	}
	return out
}

// cut divides s into what was found and what's in between.
func cut(s []rune, marks []mark) []Piece {
	hit := make([]bool, len(s))
	for _, m := range marks {
		for i := m.from; i < m.to; i++ {
			hit[i] = true
		}
	}
	out := []Piece{}
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && hit[j] == hit[i] {
			j++
		}
		out = append(out, Piece{string(s[i:j]), hit[i]})
		i = j
	}
	return out
}
