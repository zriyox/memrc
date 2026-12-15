package search

import (
	"context"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/text"
)

// What the user says brings memories to mind. Most of what people say is about
// nothing saved, and a memory beside the point does more harm than none, so
// one has to make its case: a title that shares rare enough words with what was
// said, or strength. Strength is the search score, plus promptWord for every
// word shared that means something, plus as much again for one in the title. A
// score alone adds up over glue and chatter, and words alone don't say how rare
// they are; together they tell the right memory from a wrong one far better
// than either. The numbers come from replaying real ones.
const (
	promptShortest = 4    // characters; "ok" and "go on" bring nothing to mind
	promptLooks    = 8    // how many hits are weighed
	promptHits     = 3    // how many are told
	promptSure     = 6.0  // how rare the words a title shares must add up to
	promptPointed  = 3.0  // or this, when the title has half of what was said
	promptPart     = 0.15 // and how much of the title that has to be
	promptWord     = 8.0  // what a shared word adds to a score
	promptRare     = 3.0  // how rare it has to be to add all of that
	promptStrong   = 42.0 // strength that tells a memory
	// promptMaybe is strength that may well be it. Those are named by title
	// only, which costs little, and the agent reads the one that fits.
	promptMaybe  = 35.0
	promptMaybes = 3 // how many are named
	// promptBeside is how strong a memory has to be next to the strongest.
	promptBeside = 0.6
	// promptBrief is how many words are weighed as one. A longer message, with a
	// log or a page pasted in, would score high against anything, so it goes a
	// sentence at a time. Each sentence is one more chance to be wrong: there a
	// memory has to be stronger, and none is named on the off chance.
	promptBrief      = 24
	promptLongStrong = 60.0
	// The more there is to find, the stronger the best wrong one gets: past
	// promptMany memories, every ten times as many ask for promptMore on top.
	promptMany    = 1000
	promptMore    = 4.0
	promptPieces  = 16 // sentences weighed: the first and the last of them
	promptSnippet = 60 // characters of where it was found
)

// Recalled is a memory, and the bit of it that fits.
type Recalled struct {
	Memory  memory.Memory
	Snippet string
	Told    bool // the conversation heard of it already
	Maybe   bool // less sure: worth its title, not its words
}

// Recall finds what may bear on what the user just said. What the conversation
// was told already is in the result too, marked, so that the caller can tell a
// new subject from more of the same. here is the current project's ID.
func (s *Service) Recall(ctx context.Context, said, here string, told map[string]bool) ([]Recalled, error) {
	said = strings.TrimSpace(said)
	if utf8.RuneCountInString(said) < promptShortest {
		return nil, nil
	}
	whole, err := s.weigher(ctx, said)
	if err != nil {
		return nil, err
	}
	parts := []*weigher{whole}
	if whole.words > promptBrief {
		parts = whole.split()
	}
	var found []weighed
	at := map[string]int{}
	for _, w := range parts {
		some, err := s.weigh(ctx, w, here, told, len(parts) > 1)
		if err != nil {
			return nil, err
		}
		for _, one := range some {
			i, ok := at[one.Memory.ID]
			switch {
			case !ok:
				at[one.Memory.ID] = len(found)
				found = append(found, one)
			case one.better(found[i]):
				found[i] = one
			}
		}
	}
	// The strongest first, and nothing that is weak beside it.
	sort.SliceStable(found, func(i, j int) bool { return found[i].strength > found[j].strength })
	for i, one := range found {
		if one.strength < promptBeside*found[0].strength {
			found = found[:i]
			break
		}
	}
	var out, maybe []Recalled
	fresh := 0
	for _, one := range found {
		switch {
		case !one.Maybe && told[one.Memory.ID]:
			out = append(out, Recalled{Memory: one.Memory, Told: true})
		case !one.Maybe && fresh < promptHits:
			out = append(out, one.Recalled)
			fresh++
		case one.Maybe && !told[one.Memory.ID] && len(maybe) < promptMaybes:
			maybe = append(maybe, one.Recalled)
		}
	}
	return append(out, maybe...), nil
}

// weighed is a memory that one thing said brought up, and how strongly.
type weighed struct {
	Recalled
	strength float64
}

func (a weighed) better(b weighed) bool {
	if a.Maybe != b.Maybe {
		return b.Maybe
	}
	return a.strength > b.strength
}

// weigh searches for one thing said and keeps what makes its case. part is true
// for a sentence out of a longer message.
func (s *Service) weigh(ctx context.Context, w *weigher, here string, told map[string]bool, part bool) ([]weighed, error) {
	hits, err := s.Find(ctx, w.text, here, promptLooks+min(len(told), promptLooks*4))
	if err != nil {
		return nil, err
	}
	more := promptMore * max(0, math.Log10(w.count/promptMany))
	f := NewFinder(w.text)
	var out []weighed
	looked := 0
	for _, h := range hits {
		m := h.Memory
		if !told[m.ID] {
			if looked++; looked > promptLooks {
				break
			}
		}
		all, err := w.shared(ctx, m.Title+"\n"+m.Summary+"\n"+m.Body+"\n"+m.Quote)
		if err != nil {
			return nil, err
		}
		titled, err := w.shared(ctx, m.Title)
		if err != nil {
			return nil, err
		}
		strength := h.Score + promptWord*(all.worth+titled.worth)
		// One word is what anything shares with something.
		tells, names := all.words > 1 && strength >= promptStrong+more, all.words > 1 && strength >= promptMaybe+more
		if part {
			tells, names = all.words > 1 && strength >= promptLongStrong+more, false
		} else if !tells {
			if tells, err = w.fits(ctx, m.Title); err != nil {
				return nil, err
			}
		}
		switch {
		case tells:
			out = append(out, weighed{Recalled{Memory: m, Snippet: snippetOf(f, m)}, strength})
		case names:
			out = append(out, weighed{Recalled{Memory: m, Maybe: true}, strength})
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
