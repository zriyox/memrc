package secret

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/vault"
)

func ringFor(r team.Repo, id int64) string { return fmt.Sprintf("ring|%s|%d", r.ID, id) }

// rings are the ones we've been given in a repository.
func (k *TeamKeys) rings(ctx context.Context, r team.Repo) (map[int64]vault.Ring, error) {
	out := map[int64]vault.Ring{}
	all, err := k.grants(ctx, r)
	if err != nil || len(all) == 0 {
		return out, err
	}
	me, err := k.team.Me(ctx, r.TeamID)
	if err != nil {
		return nil, err
	}
	id, err := k.team.Identity(ctx, r.TeamID)
	if err != nil {
		return out, nil // we haven't introduced ourselves, so nothing can be for us
	}
	for _, g := range all {
		if g.Member != me {
			continue
		}
		if ring, err := id.Ring(g.Box, ringFor(r, g.Epoch)); err == nil {
			out[g.Epoch] = ring
		}
	}
	return out, nil
}

func (k *TeamKeys) grants(ctx context.Context, r team.Repo) ([]teamapi.Grant, error) {
	all, err := k.team.Items(ctx, r, teamapi.KindGrant)
	if err != nil {
		return nil, err
	}
	var out []teamapi.Grant
	for _, it := range all {
		var g teamapi.Grant
		if json.Unmarshal(it.Data, &g) == nil {
			out = append(out, g)
		}
	}
	return out, nil
}

// ring is the one to lock things with: the newest we have. The first to share
// anything makes one.
func (k *TeamKeys) ring(ctx context.Context, r team.Repo) (int64, vault.Ring, error) {
	if _, err := k.team.Introduce(ctx, r.TeamID); err != nil {
		return 0, vault.Ring{}, err
	}
	all, err := k.rings(ctx, r)
	if err != nil {
		return 0, vault.Ring{}, err
	}
	if len(all) == 0 {
		return k.newRing(ctx, r, nil)
	}
	newest := int64(0)
	for id := range all {
		newest = max(newest, id)
	}
	return newest, all[newest], nil
}

// newRing makes a ring for ourselves and others.
func (k *TeamKeys) newRing(ctx context.Context, r team.Repo, others []string) (int64, vault.Ring, error) {
	me, err := k.team.Me(ctx, r.TeamID)
	if err != nil {
		return 0, vault.Ring{}, err
	}
	id, ring := time.Now().UnixMicro(), vault.NewRing()
	for _, m := range append([]string{me}, others...) {
		if err := k.give(ctx, r, m, id, ring); err != nil {
			return 0, ring, err
		}
	}
	return id, ring, nil
}

// give locks a ring for a member.
func (k *TeamKeys) give(ctx context.Context, r team.Repo, member string, id int64, ring vault.Ring) error {
	public, err := k.publicOf(ctx, r.TeamID, member)
	if err != nil {
		return err
	}
	box, err := ring.For(public, ringFor(r, id))
	if err != nil {
		return err
	}
	_, err = k.team.Put(ctx, r, teamapi.Item{Kind: teamapi.KindGrant}, teamapi.Grant{Member: member, Epoch: id, Box: box})
	return err
}

func (k *TeamKeys) publicOf(ctx context.Context, teamID, member string) ([]byte, error) {
	all, err := k.team.Wide(ctx, teamID, teamapi.KindPerson)
	if err != nil {
		return nil, err
	}
	for _, it := range all {
		var p teamapi.Person
		// The server sees to it that nobody speaks for anyone else.
		if it.ID == member && it.Author == member && json.Unmarshal(it.Data, &p) == nil {
			return p.Key, nil
		}
	}
	return nil, fmt.Errorf("%s: %w", member, ErrNotFound)
}

// arrive tells the team who we are, so that a colleague's memrc can give us
// what opens the keys. Nobody has to say yes: everyone in the team may use
// them, and they come as soon as someone who has them is on.
func (k *TeamKeys) arrive(ctx context.Context, r team.Repo) error {
	if _, err := k.team.Introduce(ctx, r.TeamID); err != nil {
		return err
	}
	return ErrNotYet
}

// Arrive tells the team who we are if there's anything here we can't open.
func (k *TeamKeys) Arrive(ctx context.Context, r team.Repo) error {
	all, err := k.list(ctx, r)
	if err != nil || !slices.ContainsFunc(all, func(x Shared) bool { return x.Locked }) {
		return err
	}
	if err := k.arrive(ctx, r); err != ErrNotYet {
		return err
	}
	return nil
}

// Welcome gives everyone in the team what opens a repository's keys, if we
// have it and they don't yet. members are those still in the team; nil means
// ask the server, which only happens if there's someone to give to.
func (k *TeamKeys) Welcome(ctx context.Context, r team.Repo, members []team.Member) error {
	rings, err := k.rings(ctx, r)
	if err != nil || len(rings) == 0 {
		return err
	}
	grants, err := k.grants(ctx, r)
	if err != nil {
		return err
	}
	type given struct {
		member string
		epoch  int64
	}
	has := map[given]bool{}
	for _, g := range grants {
		has[given{g.Member, g.Epoch}] = true
	}
	people, err := k.team.Wide(ctx, r.TeamID, teamapi.KindPerson)
	if err != nil {
		return err
	}
	var short []string // who's missing a ring
	for _, it := range people {
		for epoch := range rings {
			if it.ID == it.Author && !has[given{it.ID, epoch}] {
				short = append(short, it.ID)
				break
			}
		}
	}
	if len(short) > 0 && members == nil {
		if err := k.team.Ask(ctx, r.TeamID, "GET", "/v1/members", nil, &members); err != nil {
			return err
		}
	}
	for _, m := range short {
		// Someone who left doesn't get what's new.
		if !slices.ContainsFunc(members, func(x team.Member) bool { return x.ID == m }) {
			continue
		}
		for epoch, ring := range rings {
			if !has[given{m, epoch}] {
				if err := k.give(ctx, r, m, epoch, ring); err != nil {
					return err
				}
				has[given{m, epoch}] = true
			}
		}
	}
	// An older memrc asked to be let in. It is now.
	asks, err := k.team.Items(ctx, r, teamapi.KindAsk)
	if err != nil {
		return err
	}
	for _, it := range asks {
		in := true
		for epoch := range rings {
			in = in && has[given{it.Author, epoch}]
		}
		if in {
			_, err := k.team.Put(ctx, r, teamapi.Item{ID: it.ID, Kind: teamapi.KindAsk, Rev: it.Rev, Gone: true}, teamapi.Ask{})
			if err != nil && !teamapi.Is(err, "changed") {
				return err
			}
		}
	}
	return nil
}

// ShutOut locks everything anew if someone who could open it has left. members
// are those who haven't.
func (k *TeamKeys) ShutOut(ctx context.Context, r team.Repo, members []team.Member) error {
	all, err := k.list(ctx, r)
	if err != nil {
		return err
	}
	in := func(id string) bool {
		return slices.ContainsFunc(members, func(m team.Member) bool { return m.ID == id })
	}
	grants, err := k.grants(ctx, r)
	if err != nil {
		return err
	}
	me, err := k.team.Me(ctx, r.TeamID)
	if err != nil {
		return err
	}
	left := map[int64]bool{} // rings that someone who left has
	var stay []string
	for _, g := range grants {
		switch {
		case !in(g.Member):
			left[g.Epoch] = true
		case g.Member != me && !slices.Contains(stay, g.Member):
			stay = append(stay, g.Member)
		}
	}
	all = slices.DeleteFunc(all, func(x Shared) bool { return x.Locked || !left[x.ring] })
	if len(all) == 0 {
		return nil
	}
	if _, _, err := k.newRing(ctx, r, stay); err != nil {
		return err
	}
	for _, x := range all {
		if err := k.write(ctx, r, x); err != nil && !teamapi.Is(err, "changed") { // someone else did it first
			return err
		}
	}
	return nil
}
