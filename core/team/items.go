package team

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/text"
	"github.com/zriyox/memrc/internal/vault"
)

// Item is something a team shares that isn't a memory.
type Item struct {
	teamapi.Item
	TeamID string
}

// Items lists what there is of a kind in a repository, oldest first. What's gone
// isn't listed.
func (s *Service) Items(ctx context.Context, r Repo, kind string) ([]Item, error) {
	return items(ctx, s.db.Read(), `WHERE team_id = ? AND repo = ? AND kind = ? AND gone = 0 ORDER BY at, id`, r.TeamID, r.ID, kind)
}

// Wide lists what there is of a kind for the whole team.
func (s *Service) Wide(ctx context.Context, teamID, kind string) ([]Item, error) {
	return s.Items(ctx, Repo{TeamID: teamID}, kind)
}

// Put saves an item on the server right now. An empty ID makes a new one; to
// change one, pass the Rev it had.
func (s *Service) Put(ctx context.Context, r Repo, it teamapi.Item, data any) (Item, error) {
	it, err := wrap(it, r, data)
	if err != nil {
		return Item{}, err
	}
	var got teamapi.Item
	if err := s.Ask(ctx, r.TeamID, "PUT", "/v1/items", teamapi.Put{Item: it, Proof: r.Proof}, &got); err != nil {
		return Item{}, err
	}
	out := Item{got, r.TeamID}
	return out, s.db.Tx(ctx, func(tx *sql.Tx) error { return saveItem(ctx, tx, out, false) })
}

// Queue saves an item here, and on the server as soon as that's possible.
func (s *Service) Queue(ctx context.Context, r Repo, it teamapi.Item, data any) error {
	it, err := wrap(it, r, data)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		t, err := teamByID(ctx, tx, r.TeamID)
		if err != nil {
			return err
		}
		it.Author, it.At = t.MemberID, time.Now().UnixMilli()
		return saveItem(ctx, tx, Item{it, r.TeamID}, true)
	})
}

func wrap(it teamapi.Item, r Repo, data any) (teamapi.Item, error) {
	if it.ID == "" {
		it.ID = uuid.Must(uuid.NewV7()).String()
	}
	it.Repo = r.ID
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(data)
	it.Data = bytes.TrimSpace(b.Bytes())
	return it, err
}

// pushItems sends what's been waiting.
func (s *Service) pushItems(ctx context.Context, c *teamapi.Client, t Team, proofs map[string]string, r *Report) error {
	all, err := items(ctx, s.db.Read(), `WHERE team_id = ? AND pending = 1 ORDER BY at, id`, t.ID)
	if err != nil {
		return err
	}
	for _, x := range all {
		out := x.Item
		out.Author, out.At = "", 0
		var got teamapi.Item
		err := c.Do(ctx, "PUT", "/v1/items", teamapi.Put{Item: out, Proof: proofs[x.Repo]}, &got)
		if teamapi.Is(err, "missing") {
			continue
		}
		var no *teamapi.Error
		if errors.As(err, &no) && no.Code == "changed" && no.Item != nil && !no.Item.Gone && same(no.Item.Data, out.Data) {
			// It did arrive the last time; only the answer was lost.
			got, err = *no.Item, nil
		} else if errors.As(err, &no) && no.Code == "changed" && (x.Kind == teamapi.KindDoc || x.Kind == teamapi.KindMap) {
			// Someone saved that page first. Theirs is the page now; ours is
			// kept beside it, for a person to put the two together.
			if err := s.db.Tx(ctx, func(tx *sql.Tx) error { return keepBeside(ctx, tx, x, t) }); err != nil {
				return err
			}
			continue
		}
		if errors.As(err, &no) && (no.Code == "secret" || no.Code == "personal" || no.Code == "bad" || no.Code == "changed") {
			got, err = x.Item, nil // it won't ever be accepted; keep it to ourselves
		}
		if err != nil {
			return err
		}
		r.Sent++
		if err := s.db.Tx(ctx, func(tx *sql.Tx) error { return saveItem(ctx, tx, Item{got, t.ID}, false) }); err != nil {
			return err
		}
	}
	return nil
}

// same reports whether two items say the same thing, however they're spaced.
func same(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// keepBeside turns a page that lost to someone else's into one of its own, to
// be sent like any new one. The page it was for is no longer waiting, so the
// next thing heard from the server is what it says.
func keepBeside(ctx context.Context, tx *sql.Tx, x Item, t Team) error {
	var d teamapi.Doc
	if err := json.Unmarshal(x.Data, &d); err != nil {
		return err
	}
	const mine = " (mine, saved while someone else changed it)"
	d.Title = text.Clip(d.Title, maxTitle-len(mine)) + mine
	copied, err := wrap(teamapi.Item{Kind: x.Kind}, Repo{TeamID: x.TeamID, ID: x.Repo}, d)
	if err != nil {
		return err
	}
	copied.Author, copied.At = t.MemberID, time.Now().UnixMilli()
	if err := saveItem(ctx, tx, Item{copied, x.TeamID}, true); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE team_item SET pending = 0, rev = 0 WHERE id = ?`, x.ID)
	return err
}

// Identity is how others lock something for this computer, in a team.
func (s *Service) Identity(ctx context.Context, teamID string) (vault.Identity, error) {
	v, err := vault.Load(home.KeyFile(), false)
	if err != nil {
		return vault.Identity{}, err
	}
	sealed, err := identity(ctx, s.db.Read(), teamID)
	if err != nil {
		return vault.Identity{}, err
	}
	if sealed != nil {
		secret, err := v.Open(sealed, "identity "+teamID)
		if err != nil {
			return vault.Identity{}, err
		}
		return vault.LoadIdentity(secret)
	}
	return vault.Identity{}, errNoIdentity
}

var errNoIdentity = errors.New("this computer hasn't introduced itself to the team yet")

// Introduce tells the team how to lock something for this computer, once.
func (s *Service) Introduce(ctx context.Context, teamID string) (vault.Identity, error) {
	id, err := s.Identity(ctx, teamID)
	if err == nil || !errors.Is(err, errNoIdentity) {
		return id, err
	}
	t, err := teamByID(ctx, s.db.Read(), teamID)
	if err != nil {
		return id, err
	}
	v, err := vault.Load(home.KeyFile(), true)
	if err != nil {
		return id, err
	}
	if id, err = vault.NewIdentity(); err != nil {
		return id, err
	}
	have, err := items(ctx, s.db.Read(), `WHERE id = ?`, t.MemberID)
	if err != nil {
		return id, err
	}
	it := teamapi.Item{ID: t.MemberID, Kind: teamapi.KindPerson}
	if len(have) > 0 {
		it.Rev = have[0].Rev
	}
	if _, err := s.Put(ctx, Repo{TeamID: teamID}, it, teamapi.Person{Key: id.Public()}); err != nil {
		return id, err
	}
	return id, s.db.Tx(ctx, func(tx *sql.Tx) error { return setIdentity(ctx, tx, teamID, v.Seal(id.Secret(), "identity "+teamID)) })
}

// Names says what to call everyone in a team.
func (s *Service) Names(ctx context.Context, teamID string) (map[string]string, error) {
	return names(ctx, s.db.Read(), teamID)
}

// Me is who we are in a team.
func (s *Service) Me(ctx context.Context, teamID string) (string, error) {
	t, err := teamByID(ctx, s.db.Read(), teamID)
	return t.MemberID, err
}
