// Package team shares memories with colleagues. Only what's marked as shared
// ever leaves this computer, and without a team nothing here goes online.
package team

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/vault"
)

// breather is how long a server that didn't answer is left alone.
const breather = time.Minute

var (
	// ErrNone means this project isn't shared with a team.
	ErrNone = errors.New("this project isn't shared with a team")
	// ErrAlready means we've joined that team before.
	ErrAlready = errors.New("you're already in that team")
	// ErrElsewhere means a memory isn't this project's to share. Sharing never
	// moves one: what's another project's stays there, and what's for every
	// project of the user's stays that.
	ErrElsewhere = errors.New("that memory isn't this project's; share it from its own project, or with the whole team if it's for every project")
	// ErrTaken means the project is shared with another team.
	ErrTaken = errors.New("this project is shared with another team already")
	// ErrNoRemote means there's no telling which repository a folder is.
	ErrNoRemote = errors.New("this folder has no remote repository, so it can only be yours")
	// ErrPersonal means it's about the user and stays here.
	ErrPersonal = errors.New("this is about you, so it isn't shared")
	// ErrNotSame means a server claims to be another one's successor and isn't.
	ErrNotSame = errors.New("the team moved, but that isn't its server")
	// ErrNoTeam means there's no such team here.
	ErrNoTeam = errors.New("you're not in that team")
)

// Team is one this computer is part of.
type Team struct {
	ID, URL  string
	Cert     string
	MemberID string // who we are there
	Seq      int64
	DownTill int64
	key      []byte
	token    []byte // encrypted
}

// Repo is a project we share.
type Repo struct {
	ProjectID, TeamID string
	ID, Proof, Name   string
	Seq               int64
}

// Member is someone in a team.
type Member = teamapi.Member

// Service does all of it.
type Service struct {
	db       *db.DB
	projects *project.Service
}

// New makes a Service.
func New(d *db.DB, projects *project.Service) *Service { return &Service{db: d, projects: projects} }

// Teams lists the ones we're in.
func (s *Service) Teams(ctx context.Context) ([]Team, error) { return teams(ctx, s.db.Read()) }

// Repos lists the projects we share.
func (s *Service) Repos(ctx context.Context) ([]Repo, error) { return repos(ctx, s.db.Read()) }

// Of says which team a project is shared with. It returns ErrNone if it's none.
func (s *Service) Of(ctx context.Context, projectID string) (Repo, error) {
	return repoOf(ctx, s.db.Read(), projectID)
}

// Join becomes part of the team at an address, or at the whole line a public
// server printed.
func (s *Service) Join(ctx context.Context, line, name, note, password string) (Team, error) {
	at, err := teamapi.ParseAddress(line)
	if err != nil {
		return Team{}, err
	}
	if password == "" {
		password = at.Password
	}
	c := teamapi.NewClient(at.URL, at.Cert, "")
	defer c.Close()
	key, err := greet(ctx, c)
	if err != nil {
		return Team{}, err
	}
	t := Team{ID: teamID(key), URL: at.URL, Cert: at.Cert, key: key}
	if _, err := teamByID(ctx, s.db.Read(), t.ID); err == nil {
		return Team{}, ErrAlready
	} else if !errors.Is(err, ErrNoTeam) {
		return Team{}, err
	}
	v, err := vault.Load(home.KeyFile(), true)
	if err != nil {
		return Team{}, err
	}
	var j teamapi.Joined
	if err := c.Do(ctx, "POST", "/v1/join", teamapi.Join{Name: name, Note: note, Password: password}, &j); err != nil {
		return Team{}, err
	}
	t.MemberID, t.token = j.Member.ID, v.Seal([]byte(j.Token), "team "+t.ID)
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if err := addTeam(ctx, tx, t); err != nil {
			return err
		}
		return setMembers(ctx, tx, t.ID, []Member{j.Member})
	})
	return t, err
}

// greet makes sure a server has the key it says it has.
func greet(ctx context.Context, c *teamapi.Client) (ed25519.PublicKey, error) {
	nonce := rand.Text()
	var h teamapi.Hello
	if err := c.Do(ctx, "GET", "/v1/hello?nonce="+nonce, nil, &h); err != nil {
		return nil, err
	}
	if len(h.Key) != ed25519.PublicKeySize || !ed25519.Verify(h.Key, teamapi.HelloText(nonce, h.Moved), h.Sig) {
		return nil, ErrNotSame
	}
	return h.Key, nil
}

func teamID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:16])
}

// Leave leaves a team. What we wrote ourselves stays, as our own. What others
// wrote is put away.
func (s *Service) Leave(ctx context.Context, id string) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		t, err := teamByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := letGo(ctx, tx, t, nil); err != nil {
			return err
		}
		return dropTeam(ctx, tx, id)
	})
}

// letGo stops sharing here what a team shares, all of it or one repository. The
// team keeps it.
func letGo(ctx context.Context, tx *sql.Tx, t Team, repo *string) error {
	all, err := sharedIn(ctx, tx, t.ID, repo)
	if err != nil {
		return err
	}
	for _, x := range all {
		if err := dropShared(ctx, tx, x.itemID); err != nil {
			return err
		}
		if x.author != t.MemberID {
			if err := memory.PutAway(ctx, tx, x.memoryID, "you"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) client(t Team) (*teamapi.Client, error) {
	v, err := vault.Load(home.KeyFile(), false)
	if err != nil {
		return nil, err
	}
	token, err := v.Open(t.token, "team "+t.ID)
	if err != nil {
		return nil, err
	}
	return teamapi.NewClient(t.URL, t.Cert, string(token)), nil
}

// Ask sends a team's server a request.
func (s *Service) Ask(ctx context.Context, id, method, path string, in, out any) error {
	t, err := teamByID(ctx, s.db.Read(), id)
	if err != nil {
		return err
	}
	c, err := s.client(t)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Do(ctx, method, path, in, out)
}

// Unlock tells a team's server the new password.
func (s *Service) Unlock(ctx context.Context, id, password string) error {
	if err := s.Ask(ctx, id, "POST", "/v1/unlock", teamapi.Known{Password: password}, nil); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error { return setDown(ctx, tx, id, 0) })
}

// follow goes where a server says it moved to, once it's clear that the one
// there is the same.
func (s *Service) follow(ctx context.Context, t Team, to string) (Team, error) {
	at, err := teamapi.ParseAddress(to)
	if err != nil {
		return t, err
	}
	c := teamapi.NewClient(at.URL, at.Cert, "")
	defer c.Close()
	key, err := greet(ctx, c)
	if err != nil {
		return t, err
	}
	if !key.Equal(ed25519.PublicKey(t.key)) {
		return t, ErrNotSame
	}
	t.URL, t.Cert = at.URL, at.Cert
	return t, s.db.Tx(ctx, func(tx *sql.Tx) error { return moveTeam(ctx, tx, t) })
}
