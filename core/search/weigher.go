package search

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

// weigher says how much what someone said has in common with a text.
type weigher struct {
	s     *Service
	text  string
	runs  [][]string // its words in order. Chinese that runs on is one run.
	words int        // how many different ones there are, glue aside
	count float64
	rare  map[string]float64
}

func (s *Service) weigher(ctx context.Context, said string) (*weigher, error) {
	w := &weigher{s: s, rare: map[string]float64{}}
	w.hear(said)
	var n int
	if err := s.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM memory WHERE state <> 'archived'`).Scan(&n); err != nil {
		return nil, db.Explain(err)
	}
	w.count = float64(n)
	return w, nil
}

func (w *weigher) hear(said string) {
	w.text, w.runs, w.words = said, nil, 0
	seen := map[string]bool{}
	start, wide := 0, false
	add := func(run string) {
		ts := text.Tokens(run)
		if len(ts) > 0 {
			w.runs = append(w.runs, ts)
		}
		for _, t := range ts {
			if !seen[t] && !glue(t) && !filler[t] {
				w.words++
			}
			seen[t] = true
		}
	}
	for i, r := range said {
		if is := text.Wide(r); is != wide {
			add(said[start:i])
			start, wide = i, is
		}
	}
	add(said[start:])
}

// Where a sentence ends, and where a long one can be taken apart.
const (
	sentenceEnds = "。！？!?；;\n"
	clauseEnds   = sentenceEnds + "，,、：:"
)

// split is what was said, a sentence at a time. They share what is known of
// how rare words are.
func (w *weigher) split() []*weigher {
	var out []*weigher
	add := func(said string) *weigher {
		p := &weigher{s: w.s, count: w.count, rare: w.rare}
		p.hear(said)
		return p
	}
	for _, sentence := range apart(w.text, sentenceEnds) {
		p := add(sentence)
		if p.words <= promptBrief {
			out = append(out, p)
			continue
		}
		for _, clause := range apart(sentence, clauseEnds) {
			out = append(out, add(clause))
		}
	}
	if len(out) > promptPieces {
		out = append(out[:promptPieces/2:promptPieces/2], out[len(out)-promptPieces/2:]...)
	}
	if len(out) == 0 {
		return []*weigher{w}
	}
	return out
}

// apart is the pieces of what was said that are long enough to mean something.
func apart(said, ends string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(said, func(r rune) bool { return strings.ContainsRune(ends, r) }) {
		if p = strings.TrimSpace(p); utf8.RuneCountInString(p) >= promptShortest {
			out = append(out, p)
		}
	}
	return out
}

// tally is what some shared words come to.
type tally struct {
	words int
	rare  float64 // how rare they are together
	worth float64 // how many words it's as good as: one half the store has isn't one
}

func (a tally) beats(b tally) bool {
	return a.worth > b.worth || a.worth == b.worth && a.rare > b.rare
}

// shared is the words a text has in common with what was said. Chinese comes in overlapping pairs, so one
// phrase would count two or three times over, and the pairs in between are no
// words at all: 配音语速 is 配音 and 语速, not 音语 too. Of pairs that overlap
// only the best that don't are counted, and one that shares a character with an
// everyday word isn't: 接开 in 直接开始.
func (w *weigher) shared(ctx context.Context, with string) (tally, error) {
	has := map[string]bool{}
	for _, t := range text.Tokens(with) {
		has[t] = true
	}
	total, seen := tally{}, map[string]bool{}
	for _, run := range w.runs {
		r, _ := utf8.DecodeRuneInString(run[0])
		overlap := text.Wide(r)
		var before, last tally // the best without the word before, and with it
		for i, t := range run {
			best := last
			between := overlap && (i > 0 && everyday[run[i-1]] || i+1 < len(run) && everyday[run[i+1]])
			if has[t] && !seen[t] && !chatter(t) && !between {
				rare, err := w.rareness(ctx, t)
				if err != nil {
					return tally{}, err
				}
				from := last
				if overlap {
					from = before
				}
				one := tally{from.words + 1, from.rare + rare, from.worth + min(1, rare/promptRare)}
				if one.beats(best) {
					best = one
				}
				seen[t] = true
			}
			before, last = last, best
		}
		total.words += last.words
		total.rare += last.rare
		total.worth += last.worth
	}
	return total, nil
}

// fits says whether a memory's title is about what was said, for a store too
// small for a search to score high in. Either the words they share are rare
// enough together, or the title has most of what was said and something rare
// among it: a short question is all there is to go by. And they have to be a
// fair part of the title: a long title shares a few words with almost anything.
func (w *weigher) fits(ctx context.Context, title string) (bool, error) {
	shared, err := w.shared(ctx, title)
	if err != nil || shared.rare < promptPointed {
		return false, err
	}
	all := 0.0
	seen := map[string]bool{}
	for _, t := range text.Tokens(title) {
		if seen[t] || chatter(t) {
			continue
		}
		seen[t] = true
		r, err := w.rareness(ctx, t)
		if err != nil {
			return false, err
		}
		all += r
	}
	if shared.rare < promptPart*all || shared.words == 1 && !w.names(seen) {
		return false, nil
	}
	if shared.rare >= promptSure {
		return true, nil
	}
	said, err := w.shared(ctx, w.text)
	return shared.words*2 >= said.words, err
}

// names says whether one of these words is spelled out, like gofumpt, and was
// said. Such a word is enough by itself. One pair of Chinese characters isn't:
// 异步 is in what people say about a hundred things.
func (w *weigher) names(words map[string]bool) bool {
	for _, run := range w.runs {
		for _, t := range run {
			if r, _ := utf8.DecodeRuneInString(t); words[t] && !text.Wide(r) {
				return true
			}
		}
	}
	return false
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
