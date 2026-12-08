package server

import (
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/text"
)

const (
	maxName = 60
	maxAsk  = 5000 // repositories in one question
)

// join takes a computer in. The first one gets to be admin.
func (s *Server) join(r *http.Request, _ member) (any, error) {
	var in teamapi.Join
	if err := read(r, &in); err != nil {
		return nil, err
	}
	in.Name, in.Note = text.OneLine(in.Name), text.OneLine(in.Note)
	if in.Name == "" || tooLong(in.Name) || tooLong(in.Note) {
		return nil, errBad
	}
	if err := s.checkPassword(r, in.Password); err != nil {
		return nil, err
	}
	token := newToken()
	m := teamapi.Member{ID: uuid.Must(uuid.NewV7()).String(), Name: in.Name, Note: in.Note, Seen: now()}
	err := s.tx(r.Context(), func(tx *sql.Tx) error { return addMember(r.Context(), tx, &m, tokenHash(token)) })
	if err != nil {
		return nil, err
	}
	s.hub.changed("")
	return teamapi.Joined{Token: token, Member: m}, nil
}

func tooLong(name string) bool { return utf8.RuneCountInString(name) > maxName }

func (s *Server) listMembers(r *http.Request, _ member) (any, error) {
	all, err := allMembers(r.Context(), s.db.Read())
	if err != nil {
		return nil, err
	}
	// Someone's here if their window is open, or if their AI talked to us just
	// now: most of the time people work with the window closed.
	online := s.hub.online()
	for i := range all {
		all[i].Online = online[all[i].ID] || now()-all[i].Seen < hereFor
	}
	return all, nil
}

// rename changes what the team calls someone. Anyone may; what git calls them
// stays next to it.
func (s *Server) rename(r *http.Request, _ member) (any, error) {
	var in struct {
		Note string `json:"note"`
	}
	if err := read(r, &in); err != nil {
		return nil, err
	}
	if in.Note = text.OneLine(in.Note); tooLong(in.Note) {
		return nil, errBad
	}
	err := s.tx(r.Context(), func(tx *sql.Tx) error { return setNote(r.Context(), tx, r.PathValue("id"), in.Note) })
	s.hub.changed("")
	return nil, err
}

// handOver makes someone else the admin.
func (s *Server) handOver(r *http.Request, m member) (any, error) {
	err := s.tx(r.Context(), func(tx *sql.Tx) error { return setAdmin(r.Context(), tx, m.id, r.PathValue("id")) })
	s.hub.changed("")
	return nil, err
}

// removeMember shuts someone out. What they wrote stays.
func (s *Server) removeMember(r *http.Request, m member) (any, error) {
	id := r.PathValue("id")
	if id == m.id {
		return nil, errBad // there would be nobody left to let people in
	}
	if err := s.tx(r.Context(), func(tx *sql.Tx) error { return setRemoved(r.Context(), tx, id) }); err != nil {
		return nil, err
	}
	s.hub.drop(id)
	s.hub.changed("")
	return nil, nil
}

// known tells someone which of their repositories the team shares. They only
// hear about the ones they named.
func (s *Server) known(r *http.Request, _ member) (any, error) {
	var in teamapi.Known
	if err := read(r, &in); err != nil {
		return nil, err
	}
	if len(in.IDs) > maxAsk {
		return nil, errBad
	}
	if _, err := s.who(r); err != nil {
		if err := s.checkPassword(r, in.Password); err != nil {
			return nil, err
		}
	}
	out := teamapi.KnownRepos{IDs: []string{}, Orgs: []string{}}
	for _, id := range in.IDs {
		proof, err := s.repoProof(r.Context(), id)
		if err != nil {
			return nil, err
		}
		if proof != nil {
			out.IDs = append(out.IDs, id)
		}
	}
	orgs, err := allOrgs(r.Context(), s.db.Read())
	if err != nil {
		return nil, err
	}
	for _, name := range orgs {
		out.Orgs = append(out.Orgs, teamapi.OrgHash(name))
	}
	return out, nil
}

// listRepos is for the admin, who can see everything.
func (s *Server) listRepos(r *http.Request, m member) (any, error) {
	if !m.admin {
		return nil, errAdmin
	}
	repos, err := allRepos(r.Context(), s.db.Read())
	if err != nil {
		return nil, err
	}
	orgs, err := allOrgs(r.Context(), s.db.Read())
	if err != nil {
		return nil, err
	}
	return map[string]any{"repos": repos, "orgs": orgs}, nil
}

// bindRepo shares a repository someone has.
func (s *Server) bindRepo(r *http.Request, m member) (any, error) {
	var in teamapi.Repo
	if err := read(r, &in); err != nil {
		return nil, err
	}
	in.Name = strings.ToLower(text.OneLine(in.Name))
	if len(in.ID) != 32 || len(in.Proof) != 64 || in.Name == "" || utf8.RuneCountInString(in.Name) > 200 {
		return nil, errBad
	}
	err := s.tx(r.Context(), func(tx *sql.Tx) error { return addRepo(r.Context(), tx, in, tokenHash(in.Proof), m) })
	s.hub.changed("")
	return nil, err
}

func (s *Server) unbindRepo(r *http.Request, _ member) (any, error) {
	err := s.tx(r.Context(), func(tx *sql.Tx) error { return dropRepo(r.Context(), tx, r.PathValue("id")) })
	s.hub.changed("")
	return nil, err
}

// bindOrg shares every repository of an organization. Only the admin may:
// anyone else could pull in someone's private work by naming their account.
func (s *Server) bindOrg(r *http.Request, m member) (any, error) {
	name := strings.ToLower(text.OneLine(r.PathValue("name")))
	if name == "" || tooLong(name) || strings.Contains(name, "/") {
		return nil, errBad
	}
	err := s.tx(r.Context(), func(tx *sql.Tx) error { return addOrg(r.Context(), tx, name, m.id) })
	s.hub.changed("")
	return nil, err
}

func (s *Server) unbindOrg(r *http.Request, _ member) (any, error) {
	err := s.tx(r.Context(), func(tx *sql.Tx) error {
		return dropOrg(r.Context(), tx, strings.ToLower(r.PathValue("name")))
	})
	s.hub.changed("")
	return nil, err
}
