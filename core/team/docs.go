package team

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/zriyox/memrc/core/commit"
	"github.com/zriyox/memrc/internal/teamapi"
)

// Doc is a document, or a page of the code map.
type Doc struct {
	ID, Title, Folder, Body string
	Map                     bool
	Repo                    Repo
	Who                     string
	Author                  string // their ID in the team
	At, Rev                 int64
	Mark                    *teamapi.Mark
}

// ErrNoDoc means there's no such document.
var ErrNoDoc = errors.New("no such document")

// Docs lists what there is to read about a project.
func (s *Service) Docs(ctx context.Context, r Repo) ([]Doc, error) {
	who, err := s.Names(ctx, r.TeamID)
	if err != nil {
		return nil, err
	}
	where, err := pathsHere(ctx, s.db.Read())
	if err != nil {
		return nil, err
	}
	var out []Doc
	for _, kind := range []string{teamapi.KindDoc, teamapi.KindMap} {
		all, err := s.Items(ctx, r, kind)
		if err != nil {
			return nil, err
		}
		for _, it := range all {
			var d teamapi.Doc
			if json.Unmarshal(it.Data, &d) == nil {
				out = append(out, Doc{it.ID, d.Title, d.Folder, where.in(d.Body), kind == teamapi.KindMap, r, who[it.Author], it.Author, it.At, it.Rev, d.Mark})
			}
		}
	}
	return out, nil
}

// Doc finds one, wherever it is.
func (s *Service) Doc(ctx context.Context, id string) (Doc, error) {
	all, err := s.Repos(ctx)
	if err != nil {
		return Doc{}, err
	}
	for _, r := range all {
		docs, err := s.Docs(ctx, r)
		if err != nil {
			return Doc{}, err
		}
		for _, d := range docs {
			if d.ID == id {
				return d, nil
			}
		}
	}
	return Doc{}, ErrNoDoc
}

// SaveDoc writes one, for everyone who works on the project. root is where the
// code is: a page of the map remembers what it was like.
func (s *Service) SaveDoc(ctx context.Context, d Doc, root, agent string) (Doc, error) {
	kind := teamapi.KindDoc
	if d.Map {
		kind = teamapi.KindMap
		mark, err := commit.Here(ctx, root, d.Body)
		if err != nil {
			return d, err
		}
		d.Mark = mark
	}
	where, err := pathsHere(ctx, s.db.Read())
	if err != nil {
		return d, err
	}
	it, err := s.Put(ctx, d.Repo, teamapi.Item{ID: d.ID, Kind: kind, Rev: d.Rev}, teamapi.Doc{Title: homeless(d.Title), Folder: d.Folder, Body: where.out(d.Body), Agent: agent, Mark: d.Mark})
	if err != nil {
		return d, err
	}
	return s.Doc(ctx, it.ID)
}

// RemoveDoc takes one away.
func (s *Service) RemoveDoc(ctx context.Context, d Doc) error {
	kind := teamapi.KindDoc
	if d.Map {
		kind = teamapi.KindMap
	}
	_, err := s.Put(ctx, d.Repo, teamapi.Item{ID: d.ID, Kind: kind, Rev: d.Rev, Gone: true}, struct{}{})
	return err
}

// Label says how a page compares with the code in root.
func (s *Service) Label(ctx context.Context, d Doc, root string) commit.State {
	if d.Mark == nil || len(d.Mark.Files) == 0 {
		return ""
	}
	st, err := commit.Check(ctx, root, *d.Mark)
	if err != nil {
		return ""
	}
	return st
}

// DocLabels says how each page compares with the code in root, all at once.
// Pages without a mark aren't in the result.
func (s *Service) DocLabels(ctx context.Context, all []Doc, root string) map[string]commit.State {
	var marks []teamapi.Mark
	var ids []string
	for _, d := range all {
		if d.Mark != nil && len(d.Mark.Files) > 0 {
			marks, ids = append(marks, *d.Mark), append(ids, d.ID)
		}
	}
	out := map[string]commit.State{}
	if len(marks) == 0 {
		return out
	}
	states, err := commit.CheckAll(ctx, root, marks)
	if err != nil {
		return out
	}
	for i, st := range states {
		out[ids[i]] = st
	}
	return out
}
