package team

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/commit"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/text"
)

// Page is what an agent writes for the team: a document, or a page of the code
// map. One with the same title gets replaced.
type Page struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Map   bool   `json:"map"`
	Agent string `json:"agent"`
}

const maxTitle = 80

// ErrBadPage means a page has no title, a long one, or nothing in it.
var ErrBadPage = errors.New("a page needs a title of up to 80 characters, and a text")

// Check makes sure a page may go to the team, and that the code it's about is
// in root.
func (p *Page) Check(ctx context.Context, root string) error {
	if err := p.mayShare(); err != nil || !p.Map {
		return err
	}
	return commit.Real(ctx, root, p.Body)
}

func (p *Page) mayShare() error {
	p.Title, p.Body = text.OneLine(p.Title), strings.TrimSpace(p.Body)
	all := p.Title + "\n" + p.Body
	switch h := home.User(); {
	case p.Title == "" || p.Body == "" || utf8.RuneCountInString(p.Title) > maxTitle:
		return ErrBadPage
	case someonesHome.MatchString(all), h != "" && strings.Contains(all, h):
		return ErrPersonal
	case text.HasKey(all):
		return memory.ErrLooksSecret
	}
	return nil
}

// Write saves a page here, and on the server as soon as that's possible.
func (s *Service) Write(ctx context.Context, r Repo, p Page, root string) error {
	if err := p.mayShare(); err != nil {
		return err
	}
	it, out := teamapi.Item{Kind: teamapi.KindDoc}, teamapi.Doc{Title: p.Title, Body: p.Body, Agent: p.Agent}
	if p.Map {
		it.Kind = teamapi.KindMap
		mark, err := commit.Here(ctx, root, p.Body)
		if err != nil {
			return err
		}
		out.Mark = mark
	}
	all, err := s.Docs(ctx, r)
	if err != nil {
		return err
	}
	for _, d := range all {
		if d.Map == p.Map && strings.EqualFold(d.Title, p.Title) {
			it.ID, it.Rev, out.Folder = d.ID, d.Rev, d.Folder
			break
		}
	}
	return s.Queue(ctx, r, it, out)
}
