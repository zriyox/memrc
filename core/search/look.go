package search

import (
	"context"
	"sort"
	"strings"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/text"
)

// Parts of a memory.
const (
	InSummary = "summary"
	InBody    = "body"
	InQuote   = "quote"
)

// Found is a memory, and why it was found.
type Found struct {
	Memory memory.Memory
	View   View
}

// Look is Find for people, who type one letter after another and like to know
// why they get what they get. What has everything they typed goes first.
func (s *Service) Look(ctx context.Context, words string, limit int) ([]Found, error) {
	query := matchQuery(words)
	if query == "" {
		return nil, nil
	}
	all := text.Tokens(words)
	if last := all[len(all)-1]; !filler[last] { // they may not be done with it
		query += ` OR "` + strings.ReplaceAll(last, `"`, ``) + `"*`
	}
	hits, err := s.match(ctx, query, "", max(limit, 1))
	if err != nil {
		return nil, err
	}
	f := NewFinder(words)
	out := make([]Found, 0, len(hits))
	for _, h := range hits {
		m := h.Memory
		body := Part{InBody, m.Body}
		if m.Body == m.Title {
			body.Text = ""
		}
		v, _ := f.View(m.Title, body, Part{InSummary, m.Summary}, Part{InQuote, m.Quote})
		out = append(out, Found{m, v})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].View.tier > out[j].View.tier })
	return out, nil
}
