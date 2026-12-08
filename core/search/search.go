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

// filler is what every question has in it and no answer is about. Left in, such
// words find whatever is wordiest.
var filler = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or of to in on at by for from with is are was were be been being am do does did
		have has had i you he she it we they me my your his her our their us them this that these those what which who whom whose
		when where why how many much can could would should will shall may might about into than then there here as if not no any
		some most more so just also s t d m re ve ll`) {
		m[w] = true
	}
	return m
}()

// matchQuery turns what was typed into an FTS query. Every word is quoted, so
// nothing typed can be mistaken for query syntax.
func matchQuery(words string) string {
	var all, parts []string
	seen := map[string]bool{}
	for _, t := range text.Tokens(words) {
		if seen[t] {
			continue
		}
		seen[t] = true
		all = append(all, `"`+strings.ReplaceAll(t, `"`, ``)+`"`)
		if !filler[t] {
			parts = append(parts, all[len(all)-1])
		}
	}
	if len(parts) == 0 {
		parts = all
	}
	return strings.Join(parts[:min(len(parts), maxWords)], " OR ")
}
