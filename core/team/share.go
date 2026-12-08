package team

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/zriyox/memrc/core/commit"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/text"
)

// someonesHome is a path that only makes sense on one computer.
var someonesHome = regexp.MustCompile(`/Users/[^/\s"']+/|[A-Za-z]:\\+Users\\`)

// Share gives a memory to the team: those who work on the project it's in, or
// all of them if wide. It reports whether that's how wide it got.
func (s *Service) Share(ctx context.Context, ref, projectID, root string, wide bool) (bool, error) {
	r, err := s.Of(ctx, projectID)
	if err != nil {
		return false, err
	}
	m, err := memory.New(s.db).Get(ctx, ref)
	if err != nil {
		return false, err
	}
	if err := mayShare(m); err != nil {
		return false, err
	}
	mark, err := commit.Here(ctx, root, m.Title+"\n"+m.Body)
	if err != nil {
		return false, err
	}
	if mark != nil {
		wide = false // it's about files that only this project has
	}
	home := projectID
	if wide {
		home = ""
	}
	if have, err := sharedBy(ctx, s.db.Read(), "memory_id", m.ID); err != nil || have != nil {
		// It's shared already, and stays where it is: say how wide that is.
		return have != nil && have.repo == "", err
	}
	if m.ProjectID != projectID && (m.ProjectID != "" || !wide) {
		return false, ErrElsewhere
	}
	if m.ProjectID != home {
		if _, err := memory.New(s.db).SetScope(ctx, m.ID, home, "you"); err != nil {
			return false, err
		}
	}
	return wide, s.db.Tx(ctx, func(tx *sql.Tx) error {
		if have, err := sharedBy(ctx, tx, "memory_id", m.ID); err != nil || have != nil {
			return err
		}
		t, err := teamByID(ctx, tx, r.TeamID)
		if err != nil {
			return err
		}
		x := shared{itemID: m.ID, memoryID: m.ID, teamID: t.ID, repo: r.ID, author: t.MemberID}
		if wide {
			x.repo = ""
		}
		if mark != nil {
			b, err := json.Marshal(mark)
			if err != nil {
				return err
			}
			if err := setMark(ctx, tx, m.ID, string(b)); err != nil {
				return err
			}
		}
		return saveShared(ctx, tx, x)
	})
}

// mayShare refuses what's nobody else's business.
func mayShare(m memory.Memory) error {
	all := strings.Join([]string{m.Title, m.Summary, m.Body, m.Quote}, "\n")
	switch h := home.User(); {
	case m.Kind == "user", someonesHome.MatchString(all), h != "" && strings.Contains(all, h):
		return ErrPersonal
	case text.HasKey(all):
		return memory.ErrLooksSecret
	}
	return nil
}

// Unshare takes a memory back. It stays here, as our own.
func (s *Service) Unshare(ctx context.Context, ref string) error {
	m, err := memory.New(s.db).Get(ctx, ref)
	if err != nil {
		return err
	}
	x, err := sharedBy(ctx, s.db.Read(), "memory_id", m.ID)
	if err != nil {
		return err
	}
	if x == nil {
		return ErrNone
	}
	if x.rev > 0 {
		mine, err := s.Repos(ctx)
		if err != nil {
			return err
		}
		in := teamapi.Put{Item: teamapi.Item{ID: x.itemID, Repo: x.repo, Kind: teamapi.KindMemory, Rev: x.rev, Gone: true}}
		for _, r := range mine {
			if r.ID == x.repo {
				in.Proof = r.Proof
			}
		}
		if err := s.Ask(ctx, x.teamID, "PUT", "/v1/items", in, nil); err != nil {
			return err
		}
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error { return dropShared(ctx, tx, x.itemID) })
}

// Shared says who shares a memory, and with whom.
type Shared struct {
	MemoryID, TeamID string
	Repo             string // empty for every project of the team
	Who              string // who changed it last
	Mine             bool
	Mark             string // the code it's about
}

// All lists what's shared, by memory.
func (s *Service) All(ctx context.Context) (map[string]Shared, error) {
	all, err := viewFor(ctx, s.db.Read())
	if err != nil {
		return nil, err
	}
	out := map[string]Shared{}
	for _, x := range all {
		out[x.MemoryID] = x
	}
	return out, nil
}

// Labels compares memories with the code in root. Those that fit, or that
// there's no time for, aren't in the result.
func (s *Service) Labels(ctx context.Context, root string, all []Shared) map[string]string {
	var marks []teamapi.Mark
	var ids []string
	for _, x := range all {
		var m teamapi.Mark
		if x.Mark != "" && json.Unmarshal([]byte(x.Mark), &m) == nil && len(m.Files) > 0 {
			marks, ids = append(marks, m), append(ids, x.MemoryID)
		}
	}
	out := map[string]string{}
	if len(marks) == 0 {
		return out
	}
	states, err := commit.CheckAll(ctx, root, marks)
	if err != nil {
		return out
	}
	for i, st := range states {
		if l := st.Label(); l != "" {
			out[ids[i]] = l
		}
	}
	return out
}

// State says how a memory compares with the code in root: stale, absent or
// nothing. The commit is the one it's about.
func (s *Service) State(ctx context.Context, root string, x Shared) (state, at string) {
	var m teamapi.Mark
	if x.Mark == "" || json.Unmarshal([]byte(x.Mark), &m) != nil || len(m.Files) == 0 {
		return "", ""
	}
	st, err := commit.Check(ctx, root, m)
	if err != nil || st == commit.Fresh {
		return "", ""
	}
	return string(st), m.Commit[:min(len(m.Commit), 7)]
}

// Conflict is something we wrote while a colleague was faster.
type Conflict struct {
	MemoryID string
	Mine     teamapi.Memory
}

// Conflicts lists the ones nobody has settled yet.
func (s *Service) Conflicts(ctx context.Context) ([]Conflict, error) {
	return conflicts(ctx, s.db.Read())
}

// Settle takes what we wrote after all, or forgets about it.
func (s *Service) Settle(ctx context.Context, memoryID string, mine bool) error {
	all, err := s.Conflicts(ctx)
	if err != nil {
		return err
	}
	for _, c := range all {
		if c.MemoryID != memoryID {
			continue
		}
		if mine {
			m, err := memory.New(s.db).Get(ctx, memoryID)
			if err != nil {
				return err
			}
			if _, err := memory.New(s.db).Edit(ctx, m.ID, m.Rev(), c.Mine.Title, c.Mine.Body, "you"); err != nil {
				return err
			}
		}
		return s.db.Tx(ctx, func(tx *sql.Tx) error { return dropConflict(ctx, tx, memoryID) })
	}
	return memory.ErrNotFound
}

// News is something a colleague changed.
type News struct {
	MemoryID, Title, Who string
	Num                  int64
	Gone                 bool
}

// Began notes that a session has just been told everything there is.
func (s *Service) Began(ctx context.Context, session string) error {
	if session == "" || s.db.ReadOnly() {
		return nil
	}
	if all, err := s.Teams(ctx); err != nil || len(all) == 0 {
		return err
	}
	id, err := newest(ctx, s.db.Read())
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error { return setSeen(ctx, tx, session, id) })
}

// News is what colleagues changed since a session was last told. Each thing is
// told once.
func (s *Service) News(ctx context.Context, session, projectID string) ([]News, error) {
	if session == "" || s.db.ReadOnly() {
		return nil, nil
	}
	r, err := s.Of(ctx, projectID)
	if err != nil {
		if err == ErrNone {
			err = nil
		}
		return nil, err
	}
	var out []News
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		last, err := newest(ctx, tx)
		if err != nil {
			return err
		}
		from, err := seen(ctx, tx, session)
		if err != nil || from == last {
			return err
		}
		if from >= 0 {
			if out, err = newsFor(ctx, tx, r, from); err != nil {
				return err
			}
		}
		return setSeen(ctx, tx, session, last)
	})
	return out, err
}
