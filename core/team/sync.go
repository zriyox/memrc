package team

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/teamapi"
)

// Colleague is what the history puts before the name of someone on the team.
const Colleague = "team:"

// hops is how often a server may say it moved before we stop believing it.
const hops = 3

// resting is true while a server that didn't answer is left alone.
func (t Team) resting() bool { return t.DownTill > time.Now().UnixMilli() }

// Report is what syncing did.
type Report struct{ Sent, Received int }

// Sync sends what changed here and fetches what changed elsewhere. Without a
// team it does nothing at all.
func (s *Service) Sync(ctx context.Context) (Report, error) {
	var r Report
	if s.db.ReadOnly() {
		return r, nil
	}
	all, err := s.Teams(ctx)
	if err != nil || len(all) == 0 {
		return r, err
	}
	if err := s.prune(ctx); err != nil {
		return r, err
	}
	var problems []error
	for _, t := range all {
		if !t.resting() {
			problems = append(problems, s.syncTeam(ctx, t, &r))
		}
	}
	return r, errors.Join(problems...)
}

func (s *Service) syncTeam(ctx context.Context, t Team, r *Report) error {
	before := *r
	err := s.exchange(ctx, t, r)
	for range hops {
		var said *teamapi.Error
		if !errors.As(err, &said) || said.Code != "moved" {
			break
		}
		if t, err = s.follow(ctx, t, said.Moved); err == nil {
			err = s.exchange(ctx, t, r)
		}
	}
	till := int64(0)
	if err != nil && *r == before { // if it got anywhere, it's only slow
		till = time.Now().Add(breather).UnixMilli()
	}
	if till != t.DownTill {
		// There may be no time left, but the next one shouldn't have to wait, too.
		late := context.WithoutCancel(ctx)
		if e := s.db.Tx(late, func(tx *sql.Tx) error { return setDown(late, tx, t.ID, till) }); err == nil {
			err = e
		}
	}
	return err
}

func (s *Service) exchange(ctx context.Context, t Team, r *Report) error {
	c, err := s.client(t)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := s.push(ctx, c, t, r); err != nil {
		return err
	}
	return s.pull(ctx, c, t, r)
}

// push sends what changed here.
func (s *Service) push(ctx context.Context, c *teamapi.Client, t Team, r *Report) error {
	all, err := unsent(ctx, s.db.Read(), t.ID)
	if err != nil {
		return err
	}
	proofs := map[string]string{}
	mine, err := s.Repos(ctx)
	if err != nil {
		return err
	}
	for _, x := range mine {
		proofs[x.ID] = x.Proof
	}
	for _, x := range all {
		sent, err := s.pushOne(ctx, c, t, x, proofs[x.repo])
		if err != nil {
			return err
		}
		if sent {
			r.Sent++
		}
	}
	return s.pushItems(ctx, c, t, proofs, r)
}

func (s *Service) pushOne(ctx context.Context, c *teamapi.Client, t Team, x shared, proof string) (bool, error) {
	m, it, err := s.item(ctx, x)
	if err != nil {
		return false, err
	}
	now := fingerprint(it)
	settle := func(rev int64, author string) error {
		x.rev, x.author, x.sent, x.at = rev, author, now, m.UpdatedAt
		return s.db.Tx(ctx, func(tx *sql.Tx) error { return saveShared(ctx, tx, x) })
	}
	if x.rev > 0 && now == x.sent {
		return false, settle(x.rev, x.author) // something changed that's nobody else's business
	}
	if x.rev == 0 && it.Gone {
		return false, s.db.Tx(ctx, func(tx *sql.Tx) error { return dropShared(ctx, tx, x.itemID) })
	}
	var got teamapi.Item
	err = c.Do(ctx, "PUT", "/v1/items", teamapi.Put{Item: it, Proof: proof}, &got)
	var no *teamapi.Error
	if err == nil || !errors.As(err, &no) {
		if err == nil {
			err = settle(got.Rev, t.MemberID)
		}
		return err == nil, err
	}
	switch {
	case no.Code == "changed" && no.Item != nil && x.rev == 0:
		it.Rev = no.Item.Rev // it was shared before and taken back
		if err := c.Do(ctx, "PUT", "/v1/items", teamapi.Put{Item: it, Proof: proof}, &got); err != nil {
			return false, err
		}
		return true, settle(got.Rev, t.MemberID)
	case no.Code == "changed" && no.Item != nil:
		return true, s.take(ctx, c, t, []teamapi.Item{*no.Item}, false)
	case no.Code == "missing":
		return false, nil // the team doesn't share that repository any more, or not yet
	case no.Code == "secret" || no.Code == "personal" || no.Code == "bad":
		return false, s.db.Tx(ctx, func(tx *sql.Tx) error { return dropShared(ctx, tx, x.itemID) })
	}
	return false, err
}

// item is what the server should have.
func (s *Service) item(ctx context.Context, x shared) (memory.Memory, teamapi.Item, error) {
	it := teamapi.Item{ID: x.itemID, Repo: x.repo, Kind: teamapi.KindMemory, Rev: x.rev}
	var m memory.Memory
	m, err := memory.New(s.db).Get(ctx, x.memoryID)
	if err != nil {
		return m, it, err
	}
	mark, err := markOf(ctx, s.db.Read(), m.ID)
	if err != nil {
		return m, it, err
	}
	where, err := pathsHere(ctx, s.db.Read())
	if err != nil {
		return m, it, err
	}
	it.Gone = m.State == memory.Archived
	it.Data, err = encode(m, mark, where)
	return m, it, err
}

// encode is what the team gets. A title is short, so only the user's name goes
// out of it; the rest says which repository a file is in.
func encode(m memory.Memory, mark string, where paths) (json.RawMessage, error) {
	out := teamapi.Memory{Title: homeless(m.Title), Summary: where.out(m.Summary), Body: where.out(m.Body), Quote: where.out(m.Quote), Kind: m.Kind, Agent: m.Agent}
	if mark != "" {
		if err := json.Unmarshal([]byte(mark), &out.Mark); err != nil {
			return nil, err
		}
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(out)
	return bytes.TrimSpace(b.Bytes()), err
}

// fingerprint is the same for two items that say the same.
func fingerprint(it teamapi.Item) string {
	said := string(it.Data)
	if it.Gone {
		said = "gone"
	}
	sum := sha256.Sum256([]byte(said))
	return hex.EncodeToString(sum[:])
}

// pull fetches what changed elsewhere.
func (s *Service) pull(ctx context.Context, c *teamapi.Client, t Team, r *Report) error {
	for {
		t, err := teamByID(ctx, s.db.Read(), t.ID)
		if err != nil {
			return err
		}
		in, err := s.position(ctx, t)
		if err != nil {
			return err
		}
		var got teamapi.Changes
		if err := c.Do(ctx, "POST", "/v1/sync", in, &got); err != nil {
			return err
		}
		if len(got.Items) > 0 {
			if err := s.take(ctx, c, t, got.Items, true); err != nil {
				return err
			}
			r.Received += len(got.Items)
		}
		if !got.More {
			return nil
		}
	}
}

// position is how far we got in everything a team shares with us.
func (s *Service) position(ctx context.Context, t Team) (teamapi.Sync, error) {
	in := teamapi.Sync{At: map[string]int64{"": t.Seq}, Proofs: map[string]string{}}
	all, err := s.Repos(ctx)
	if err != nil {
		return in, err
	}
	for _, r := range all {
		if r.TeamID != t.ID {
			continue
		}
		// Two folders can be the same repository. The one that's behind counts.
		if at, ok := in.At[r.ID]; !ok || r.Seq < at {
			in.At[r.ID] = r.Seq
		}
		in.Proofs[r.ID] = r.Proof
	}
	return in, nil
}

// take stores items from the server.
func (s *Service) take(ctx context.Context, c *teamapi.Client, t Team, items []teamapi.Item, inOrder bool) error {
	who, err := s.people(ctx, c, t, items)
	if err != nil {
		return err
	}
	all, err := s.Repos(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		for _, it := range items {
			project := ""
			if i := slices.IndexFunc(all, func(r Repo) bool { return r.TeamID == t.ID && r.ID == it.Repo }); i >= 0 {
				project = all[i].ProjectID
			} else if it.Repo != "" {
				continue
			}
			if it.Kind != teamapi.KindMemory {
				err = saveItem(ctx, tx, Item{it, t.ID}, false)
			} else {
				err = takeOne(ctx, tx, t, it, project, Colleague+who[it.Author])
			}
			if err != nil {
				return err
			}
			if inOrder {
				if err := reached(ctx, tx, t.ID, it.Repo, it.Seq); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// people says who wrote items, asking the server if there's someone new.
func (s *Service) people(ctx context.Context, c *teamapi.Client, t Team, items []teamapi.Item) (map[string]string, error) {
	who, err := names(ctx, s.db.Read(), t.ID)
	if err != nil || !slices.ContainsFunc(items, func(it teamapi.Item) bool { return who[it.Author] == "" }) {
		return who, err
	}
	var all []Member
	if err := c.Do(ctx, "GET", "/v1/members", nil, &all); err != nil {
		return nil, err
	}
	if err := s.db.Tx(ctx, func(tx *sql.Tx) error { return setMembers(ctx, tx, t.ID, all) }); err != nil {
		return nil, err
	}
	return names(ctx, s.db.Read(), t.ID)
}

func takeOne(ctx context.Context, tx *sql.Tx, t Team, it teamapi.Item, project, who string) error {
	// What a server calls a thing is only ever its own name for it: never a
	// number like m12, which would be whatever memory has that number here.
	if _, err := uuid.Parse(it.ID); err != nil {
		return nil
	}
	have, err := sharedBy(ctx, tx, "item_id", it.ID)
	if err != nil || have != nil && (have.rev >= it.Rev || have.teamID != t.ID) {
		return err
	}
	if have == nil && it.Gone {
		// Nothing of ours follows it. If we have a memory by that name, it's one we
		// took back ourselves, and taking it back isn't throwing it away.
		return nil
	}
	var said teamapi.Memory
	if !it.Gone {
		if err := json.Unmarshal(it.Data, &said); err != nil {
			return nil // not something we'd understand
		}
	}
	x := shared{itemID: it.ID, memoryID: it.ID, teamID: t.ID, repo: it.Repo, rev: it.Rev, author: it.Author}
	if have != nil {
		x.memoryID = have.memoryID
		if err := keepMine(ctx, tx, *have, it); err != nil {
			return err
		}
	} else if _, err := memory.InTx(ctx, tx, it.ID); err == nil {
		// One of ours from before, shared again. Whatever was written since
		// is set aside like any other clash, not written over.
		if err := keepMine(ctx, tx, shared{memoryID: it.ID}, it); err != nil {
			return err
		}
	} else if !errors.Is(err, memory.ErrNotFound) {
		return err
	}
	// Files are in this computer's folders.
	where, err := pathsHere(ctx, tx)
	if err != nil {
		return err
	}
	id, err := memory.Receive(ctx, tx, memory.Received{
		ID: x.memoryID, ProjectID: project, Title: said.Title, Summary: where.in(said.Summary),
		Body: where.in(said.Body), Quote: where.in(said.Quote), Kind: kindOf(said.Kind), Agent: said.Agent, Gone: it.Gone, Who: who,
	})
	if err != nil || id == "" {
		return err
	}
	if id != x.memoryID {
		// We had the same thing already. It's ours, whoever wrote theirs.
		if other, err := sharedBy(ctx, tx, "memory_id", id); err != nil || other != nil {
			return err
		}
		x.memoryID, x.author = id, t.MemberID
	}
	m, err := memory.InTx(ctx, tx, id)
	if err != nil {
		return err
	}
	x.sent, x.at = fingerprint(it), m.UpdatedAt
	mark := ""
	if said.Mark != nil {
		b, err := json.Marshal(said.Mark)
		if err != nil {
			return err
		}
		mark = string(b)
	}
	if !it.Gone {
		if err := setMark(ctx, tx, id, mark); err != nil {
			return err
		}
	}
	return saveShared(ctx, tx, x)
}

func kindOf(k string) string {
	switch k {
	case "feedback", "reference":
		return k
	}
	return "project"
}

// keepMine sets aside what we wrote if someone else was faster.
func keepMine(ctx context.Context, tx *sql.Tx, x shared, theirs teamapi.Item) error {
	m, err := memory.InTx(ctx, tx, x.memoryID)
	if err != nil {
		return err
	}
	mark, err := markOf(ctx, tx, m.ID)
	if err != nil {
		return err
	}
	where, err := pathsHere(ctx, tx)
	if err != nil {
		return err
	}
	data, err := encode(m, mark, where)
	if err != nil {
		return err
	}
	mine := fingerprint(teamapi.Item{Data: data, Gone: m.State == memory.Archived})
	if mine == x.sent || mine == fingerprint(theirs) {
		return nil
	}
	return addConflict(ctx, tx, m.ID, string(data))
}
