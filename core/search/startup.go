package search

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/text"
)

// What a session starts with stays this small however much is saved. Claude
// cuts off anything past 10,000 characters, so that's the hard limit.
const (
	projectBudget = 6000
	keysBudget    = 300
	totalBudget   = 8000
	maxCharacters = 9500
)

// Brief is what a new session gets to see.
type Brief struct {
	Text   string
	Shown  int
	Hidden int
	Tokens int
}

// Startup picks what a session starts with. p is nil outside any project, and
// command is how the agent should call memrc, and keys what keys there are.
func (s *Service) Startup(ctx context.Context, p *project.Project, command string, keys []string) (Brief, error) {
	global, err := s.memories.List(ctx, memory.Filter{Global: true})
	if err != nil {
		return Brief{}, err
	}
	var local []memory.Memory
	name := ""
	if p != nil {
		name = " for " + text.OneLine(p.Name)
	}
	if p != nil && p.ID != "" {
		all, err := s.memories.List(ctx, memory.Filter{ProjectID: p.ID})
		if err != nil {
			return Brief{}, err
		}
		for _, m := range all {
			if m.ProjectID == p.ID {
				local = append(local, m)
			}
		}
	}
	var b builder
	b.add(fmt.Sprintf("memrc: your memory%s.\nRead one: %s show m12    Search every project: %s recall \"words\"\n"+
		"Save what you learn on your own. Don't ask first.\n", name, command, command))
	b.keys(command, keys)
	b.section("\nEverywhere:\n", global, memory.GlobalBudget, memory.Memory.Brief)
	b.section("\nThis project:\n", local, projectBudget, func(m memory.Memory) string { return m.Ref() + " " + m.Title })
	if b.hidden > 0 {
		b.add(fmt.Sprintf("%d more. Search to find them.\n", b.hidden))
	}
	out := b.String()
	return Brief{Text: out, Shown: b.shown, Hidden: b.hidden, Tokens: text.Estimate(out)}, nil
}

// builder adds lines while there's room.
type builder struct {
	strings.Builder
	tokens, characters int
	shown, hidden      int
}

// reserve is kept free for the line that says how many didn't fit.
const reserve = 60

func (b *builder) add(s string) {
	b.WriteString(s)
	b.tokens += text.Estimate(s)
	b.characters += utf8.RuneCountInString(s)
}

func (b *builder) fits(s string) bool {
	return b.tokens+text.Estimate(s) <= totalBudget-reserve/4 && b.characters+utf8.RuneCountInString(s) <= maxCharacters-reserve
}

// keys lists what keys there are, never what they say.
func (b *builder) keys(command string, all []string) {
	used := 0
	for i, k := range all {
		s := k + "\n"
		if i == 0 {
			s = fmt.Sprintf("\nKeys (use one: %s secret run \"name\" --note \"what for\" -- command):\n", command) + s
		}
		if used += text.Estimate(s); used > keysBudget {
			b.add(fmt.Sprintf("and %d more: %s secret list\n", len(all)-i, command))
			return
		}
		b.add(s)
	}
}

func (b *builder) section(head string, all []memory.Memory, budget int, line func(memory.Memory) string) {
	rank(all)
	used := 0
	for _, m := range all {
		if m.State != memory.Live {
			b.hidden++
			continue
		}
		s := line(m) + "\n"
		cost := text.Estimate(s)
		if head != "" {
			s = head + s
		}
		if used+cost > budget || !b.fits(s) {
			b.hidden++
			continue
		}
		b.add(s)
		used += cost
		b.shown++
		head = ""
	}
}

// rank puts pinned memories first, then the ones used lately, then new ones.
func rank(all []memory.Memory) {
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if a.UsedAt != b.UsedAt {
			return a.UsedAt > b.UsedAt
		}
		return a.UpdatedAt > b.UpdatedAt
	})
}
