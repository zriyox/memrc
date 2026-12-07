// Package search finds memories, and picks the ones a session starts with.
package search

import (
	"context"
	"strings"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

// How much a hit counts depending on where it's from. Other projects still
// show up, just lower down.
const (
	fromHere   = 1.0
	fromGlobal = 0.9
	fromOthers = 0.6
)

// maxWords keeps a pasted page from turning into a thousand-word query.
const maxWords = 64

// Hit is one result.
type Hit struct {
	Memory memory.Memory
	Score  float64
}

// Service searches.
type Service struct {
	db       *db.DB
	memories *memory.Service
}

// New makes a Service.
func New(d *db.DB, m *memory.Service) *Service { return &Service{db: d, memories: m} }

// Find looks for memories in every project. One shared word is enough to match;
// the more the better. here is the current project's ID, whose memories go
// first; leave it empty to treat all projects alike.
func (s *Service) Find(ctx context.Context, words, here string, limit int) ([]Hit, error) {
	query := matchQuery(words)
	if query == "" {
		return nil, nil
	}
	return s.match(ctx, query, here, max(limit, 1))
}

// matchQuery turns what was typed into an FTS query. Every word is quoted, so
// nothing typed can be mistaken for query syntax.
func matchQuery(words string) string {
	seen := map[string]bool{}
	var parts []string
	for _, t := range text.Tokens(words) {
		if seen[t] || len(parts) == maxWords {
			continue
		}
		seen[t] = true
		parts = append(parts, `"`+strings.ReplaceAll(t, `"`, ``)+`"`)
	}
	return strings.Join(parts, " OR ")
}
