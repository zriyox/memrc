package search

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

// What the user says brings memories to mind. Most of what people say is about
// nothing saved, and a memory beside the point does more harm than none, so
// only a title that shares rare enough words with it counts.
const (
	promptShortest = 4    // characters; "ok" and "go on" bring nothing to mind
	promptLooks    = 8    // how many hits are weighed
	promptHits     = 3    // how many are told
	promptSure     = 6.0  // how rare the words a title shares must add up to
	promptPointed  = 3.0  // or this, when the title has half of what was said
	promptPart     = 0.15 // and how much of the title that has to be
	promptSnippet  = 60   // characters of where it was found
)

// Recalled is a memory, and the bit of it that fits.
type Recalled struct {
	Memory  memory.Memory
	Snippet string
	Told    bool // the conversation heard of it already
}

// Recall finds what may bear on what the user just said. What the conversation
// was told already is in the result too, marked, so that the caller can tell a
// new subject from more of the same. here is the current project's ID.
func (s *Service) Recall(ctx context.Context, said, here string, told map[string]bool) ([]Recalled, error) {
	said = strings.TrimSpace(said)
	if utf8.RuneCountInString(said) < promptShortest {
		return nil, nil
	}
	hits, err := s.Find(ctx, said, here, promptLooks+min(len(told), promptLooks*4))
	if err != nil || len(hits) == 0 {
		return nil, err
	}
	w, err := s.weigher(ctx, said)
	if err != nil {
		return nil, err
	}
	f := NewFinder(said)
	var out []Recalled
	looked, fresh := 0, 0
	for _, h := range hits {
		m := h.Memory
		if !told[m.ID] {
			if looked++; looked > promptLooks {
				break
			}
		}
		fits, err := w.fits(ctx, m.Title)
		if err != nil {
			return nil, err
		}
		if !fits {
			continue
		}
		if told[m.ID] {
			out = append(out, Recalled{Memory: m, Told: true})
			continue
		}
		out = append(out, Recalled{Memory: m, Snippet: snippetOf(f, m)})
		if fresh++; fresh == promptHits {
			break
		}
	}
	return out, nil
}

// snippetOf is where in a memory the words are, or what it says in short.
func snippetOf(f Finder, m memory.Memory) string {
	body := m.Body
	if body == m.Title {
		body = ""
	}
	v, _ := f.View(m.Title, Part{InBody, body}, Part{InQuote, m.Quote})
	var b strings.Builder
	for _, p := range v.Snippet {
		b.WriteString(p.Text)
	}
	s := b.String()
	if s == "" && m.Summary != m.Title {
		s = m.Summary
	}
	return text.Clip(text.OneLine(s), promptSnippet)
}

// weigher says how rare the words someone said are.
type weigher struct {
	s     *Service
	said  map[string]bool
	words int // how many of them mean something
	count float64
	rare  map[string]float64
}

func (s *Service) weigher(ctx context.Context, said string) (*weigher, error) {
	w := &weigher{s: s, said: map[string]bool{}, rare: map[string]float64{}}
	for _, t := range text.Tokens(said) {
		if !w.said[t] && !glue(t) && !filler[t] {
			w.words++
		}
		w.said[t] = true
	}
	var n int
	if err := s.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM memory WHERE state <> 'archived'`).Scan(&n); err != nil {
		return nil, db.Explain(err)
	}
	w.count = float64(n)
	return w, nil
}

// fits says whether a memory's title is about what was said. Either the words
// they share are rare enough together, or the title has most of what was said
// and something rare among it: a short question is all there is to go by.
// And the words they share have to be a fair part of the title: a long title
// shares a few words with almost anything.
// Only the title: a summary is longer, and more of it is there by chance. What
// this misses, the agent can still search for.
func (w *weigher) fits(ctx context.Context, title string) (bool, error) {
	sum, all, shared := 0.0, 0.0, 0
	seen := map[string]bool{}
	for _, t := range text.Tokens(title) {
		if seen[t] || glue(t) || filler[t] {
			continue
		}
		seen[t] = true
		r, err := w.rareness(ctx, t)
		if err != nil {
			return false, err
		}
		all += r
		if w.said[t] {
			sum += r
			shared++
		}
	}
	if all == 0 || sum < promptPart*all {
		return false, nil
	}
	return sum >= promptSure || sum >= promptPointed && shared > 0 && shared*2 >= w.words, nil
}

// glueWords are the characters Chinese holds sentences together with. Two
// characters with one of them are mostly where one word ends and the next
// begins, which is rare and means nothing: 的决 in 的决定.
const glueWords = "的了是我你他她它们这那个一吗呢吧啊呀把被给得地着和与就都也还再又很"

func glue(t string) bool {
	r := []rune(t)
	return len(r) == 2 && text.Wide(r[0]) && strings.ContainsAny(t, glueWords)
}

// rareness is the inverse document frequency of a word: 0 for one everything
// has, more the fewer have it.
func (w *weigher) rareness(ctx context.Context, word string) (float64, error) {
	if r, ok := w.rare[word]; ok {
		return r, nil
	}
	var n int
	q := `"` + strings.ReplaceAll(word, `"`, ``) + `"`
	if err := w.s.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM memory_fts WHERE memory_fts MATCH ?`, q).Scan(&n); err != nil {
		return 0, fmt.Errorf("search: %w", db.Explain(err))
	}
	r := max(0, math.Log(w.count/float64(n+1)))
	w.rare[word] = r
	return r, nil
}
