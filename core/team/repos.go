package team

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/gitinfo"
	"github.com/zriyox/memrc/internal/teamapi"
)

// nameOf is the owner/repo in a remote address. The host doesn't matter: the
// same server goes by many names.
func nameOf(remote string) string {
	parts := strings.Split(strings.Trim(remote, "/"), "/")
	if len(parts) < 3 { // host, owner, repo
		return ""
	}
	return strings.ToLower(strings.Join(parts[len(parts)-2:], "/"))
}

// Names are what a folder's repository goes by, owner/repo.
func Names(p project.Place) []string {
	var out []string
	for _, r := range p.Remotes {
		if n := nameOf(r); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// identify works out which repository a folder is.
func identify(ctx context.Context, root string) (teamapi.Repo, error) {
	place, err := project.Locate(root)
	if err != nil {
		return teamapi.Repo{}, err
	}
	names := Names(place)
	if len(names) == 0 {
		return teamapi.Repo{}, ErrNoRemote
	}
	first, err := gitinfo.FirstCommit(ctx, root)
	if err != nil {
		return teamapi.Repo{}, err
	}
	name := names[0]
	if n := nameOf(place.Remotes["origin"]); n != "" {
		name = n
	}
	return teamapi.RepoOf(first, name), nil
}

// Bind shares a project with a team.
func (s *Service) Bind(ctx context.Context, id string, p project.Project) error {
	if have, err := s.Of(ctx, p.ID); err == nil {
		if have.TeamID != id {
			return ErrTaken
		}
		return nil
	}
	r, err := identify(ctx, p.Root)
	if err != nil {
		return err
	}
	if err := s.Ask(ctx, id, "PUT", "/v1/repos", r, nil); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		return addRepo(ctx, tx, Repo{ProjectID: p.ID, TeamID: id, ID: r.ID, Proof: r.Proof, Name: r.Name})
	})
}

// Unbind stops sharing a project from this computer.
func (s *Service) Unbind(ctx context.Context, projectID string) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		r, err := repoOf(ctx, tx, projectID)
		if err != nil {
			return err
		}
		return unbind(ctx, tx, r)
	})
}

func unbind(ctx context.Context, tx *sql.Tx, r Repo) error {
	t, err := teamByID(ctx, tx, r.TeamID)
	if err != nil {
		return err
	}
	if err := letGo(ctx, tx, t, &r.ID); err != nil {
		return err
	}
	return dropRepo(ctx, tx, r)
}

// Choice is a project that could be shared.
type Choice struct {
	Project project.Project
	Name    string // owner/repo
	Known   bool   // colleagues share it already
	Why     error  // why it can't be, if it can't
}

// Choices looks at projects and says which the team at an address already
// shares. The server is only told numbers nobody can guess the code from.
func (s *Service) Choices(ctx context.Context, ask func(teamapi.Known) (teamapi.KnownRepos, error), all []project.Project) ([]Choice, error) {
	out := make([]Choice, 0, len(all))
	ids := map[string]int{}
	in := teamapi.Known{IDs: []string{}}
	for _, p := range all {
		r, err := identify(ctx, p.Root)
		out = append(out, Choice{Project: p, Name: r.Name, Why: err})
		if err == nil {
			ids[r.ID] = len(out) - 1
			in.IDs = append(in.IDs, r.ID)
		}
	}
	known, err := ask(in)
	if err != nil {
		return nil, err
	}
	for _, id := range known.IDs {
		if i, ok := ids[id]; ok {
			out[i].Known = true
		}
	}
	for i := range out {
		owner, _, _ := strings.Cut(out[i].Name, "/")
		if out[i].Why == nil && slices.Contains(known.Orgs, teamapi.OrgHash(owner)) {
			out[i].Known = true
		}
	}
	return out, nil
}

// Look says what can be said about a project without asking anyone.
func (s *Service) Look(ctx context.Context, p project.Project) Choice {
	r, err := identify(ctx, p.Root)
	return Choice{Project: p, Name: r.Name, Why: err}
}

// Adopt shares a project with whichever of our teams already shares it, if
// any. It's how a repository someone just got starts working by itself.
func (s *Service) Adopt(ctx context.Context, p project.Project) error {
	all, err := s.Teams(ctx)
	if err != nil || len(all) == 0 || p.ID == "" || p.Root == "" {
		return err
	}
	if _, err := s.Of(ctx, p.ID); !errors.Is(err, ErrNone) {
		return err
	}
	for _, t := range all {
		if t.resting() {
			continue
		}
		found, err := s.Choices(ctx, func(in teamapi.Known) (out teamapi.KnownRepos, err error) {
			if len(in.IDs) == 0 {
				return out, nil
			}
			return out, s.Ask(ctx, t.ID, "POST", "/v1/known", in, &out)
		}, []project.Project{p})
		if err != nil {
			return err
		}
		if found[0].Known {
			return s.Bind(ctx, t.ID, p)
		}
	}
	return nil
}

// AdoptAll is Adopt for every project there is, asking each team once. It
// doesn't depend on an agent starting a session there in time, and it says how
// many it brought in. One project's trouble is no reason to skip the others.
func (s *Service) AdoptAll(ctx context.Context, all []project.Project) (int, error) {
	teams, err := s.Teams(ctx)
	if err != nil || len(teams) == 0 {
		return 0, err
	}
	var loose []project.Project
	for _, p := range all {
		if p.ID == "" || p.Root == "" {
			continue
		}
		if _, err := s.Of(ctx, p.ID); errors.Is(err, ErrNone) {
			loose = append(loose, p)
		}
	}
	n := 0
	var problems []error
	for _, t := range teams {
		if t.resting() || len(loose) == 0 {
			continue
		}
		found, err := s.Choices(ctx, func(in teamapi.Known) (out teamapi.KnownRepos, err error) {
			if len(in.IDs) == 0 {
				return out, nil
			}
			return out, s.Ask(ctx, t.ID, "POST", "/v1/known", in, &out)
		}, loose)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		var rest []project.Project
		for _, c := range found {
			if !c.Known {
				rest = append(rest, c.Project)
				continue
			}
			if err := s.Bind(ctx, t.ID, c.Project); err != nil {
				problems = append(problems, err)
				continue
			}
			n++
		}
		loose = rest
	}
	return n, errors.Join(problems...)
}

// prune notices repositories that aren't on this computer any more.
func (s *Service) prune(ctx context.Context) error {
	all, err := s.Repos(ctx)
	if err != nil {
		return err
	}
	for _, r := range all {
		places, err := placesOf(ctx, s.db.Read(), r.ProjectID)
		if err != nil {
			return err
		}
		if deleted(places) {
			if err := s.Unbind(ctx, r.ProjectID); err != nil {
				return err
			}
		}
	}
	return nil
}

// deleted is true if none of the places a project was in is there. A place
// whose surroundings are gone as well is probably on a disk that isn't plugged
// in.
func deleted(places []string) bool {
	for _, p := range places {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if _, err := os.Stat(filepath.Dir(p)); err != nil {
			return false
		}
	}
	return len(places) > 0
}
