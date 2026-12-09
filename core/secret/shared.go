package secret

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/vault"
)

// Environments a key can be for. People may name others.
const (
	Dev  = "dev"
	Test = "test"
	Prod = "prod"
)

// What can happen to a shared key.
const (
	Used    = "used"
	Seen    = "seen"
	Swapped = "replaced"
	Given   = "shared"
)

var (
	// ErrNotYet means no colleague who has the keys has been on since we came.
	ErrNotYet = errors.New("this project's keys open for you as soon as a colleague's memrc is on; nobody has to say yes. Try again in a minute")
	// ErrWhichEnv means it has to be said which environment is meant.
	ErrWhichEnv = errors.New("say which environment it's for with --env")
	// ErrNoEnv means the key has nothing for that environment.
	ErrNoEnv = errors.New("this key has nothing for that environment")
)

// Env is what people call an environment, in one spelling.
func Env(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for env, also := range map[string][]string{
		Dev:  {"development", "local", "开发", "开发环境", "本地"},
		Test: {"testing", "staging", "stage", "uat", "qa", "测试", "测试环境", "预发"},
		Prod: {"production", "live", "生产", "生产环境", "线上", "正式"},
	} {
		if slices.Contains(also, name) {
			return env
		}
	}
	return name
}

// field is one thing it takes to use a key.
type field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret,omitempty"`
}

// content is what a shared key says, by environment.
type content map[string][]field

// Shared is a key that a project's colleagues share.
type Shared struct {
	ID, Name, Group string
	Envs            []SharedEnv
	Locked          bool // no colleague has given us what opens it yet
	Who             string
	Author          string // their ID in the team
	At              int64
	rev             int64
	ring            int64
	inside          content
}

// SharedEnv is what a shared key has for one environment.
type SharedEnv struct {
	Name   string
	Params []Param
}

// TeamKeys keeps the keys a team shares. Everything that leaves this computer
// is locked first, and only unlocked to be used.
type TeamKeys struct {
	own  *Service
	team *team.Service
}

// NewTeamKeys makes one.
func NewTeamKeys(own *Service, t *team.Service) *TeamKeys { return &TeamKeys{own, t} }

// List says what keys a project's colleagues share.
func (k *TeamKeys) List(ctx context.Context, projectID string) ([]Shared, error) {
	r, err := k.team.Of(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return k.list(ctx, r)
}

func (k *TeamKeys) list(ctx context.Context, r team.Repo) ([]Shared, error) {
	all, err := k.team.Items(ctx, r, teamapi.KindKey)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	rings, err := k.rings(ctx, r)
	if err != nil {
		return nil, err
	}
	who, err := k.team.Names(ctx, r.TeamID)
	if err != nil {
		return nil, err
	}
	var out []Shared
	for _, it := range all {
		var said teamapi.Key
		if json.Unmarshal(it.Data, &said) != nil {
			continue
		}
		x := Shared{ID: it.ID, Name: said.Name, Group: said.Group, Who: who[it.Author], Author: it.Author, At: it.At, rev: it.Rev, ring: said.Epoch}
		ring, ok := rings[said.Epoch]
		if ok {
			x.inside, err = unlock(ring, r, it.ID, said.Box)
		}
		if x.Locked = !ok || err != nil; x.Locked {
			for _, e := range said.Envs {
				x.Envs = append(x.Envs, SharedEnv{Name: e})
			}
		}
		for _, e := range envs(x.inside) {
			se := SharedEnv{Name: e}
			for _, f := range x.inside[e] {
				p := Param{Name: f.Name, Secret: f.Secret}
				if !f.Secret {
					p.Plain = f.Value
				}
				se.Params = append(se.Params, p)
			}
			x.Envs = append(x.Envs, se)
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b Shared) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// envs lists environments in the order people think of them.
func envs(c content) []string {
	order := map[string]int{Dev: 1, Test: 2, Prod: 9}
	var out []string
	for e := range c {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b string) int {
		at := func(e string) int {
			if n, ok := order[e]; ok {
				return n
			}
			return 5
		}
		if at(a) != at(b) {
			return at(a) - at(b)
		}
		return strings.Compare(a, b)
	})
	return out
}

func lockedTo(r team.Repo, id string) string { return "key|" + r.ID + "|" + id }

func unlock(ring vault.Ring, r team.Repo, id string, box []byte) (content, error) {
	raw, err := ring.Open(box, lockedTo(r, id))
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	var c content
	return c, json.Unmarshal(raw, &c)
}

// Find is one of a project's shared keys, by name or ID.
func (k *TeamKeys) Find(ctx context.Context, projectID, ref string) (Shared, team.Repo, error) {
	r, err := k.team.Of(ctx, projectID)
	if err != nil {
		return Shared{}, r, err
	}
	all, err := k.list(ctx, r)
	if err != nil {
		return Shared{}, r, err
	}
	for _, x := range all {
		if x.ID == ref || strings.EqualFold(x.Name, ref) {
			return x, r, nil
		}
	}
	return Shared{}, r, ErrNotFound
}

// Share gives one of the user's own keys to a project's colleagues, for one
// environment. Only the user may decide that.
func (k *TeamKeys) Share(ctx context.Context, projectID, ref, name, group, env string, by By) error {
	fields, err := k.own.fields(ctx, ref)
	if err != nil {
		return err
	}
	return k.Save(ctx, projectID, name, group, env, fields, by)
}

// fields is what a key of the user's own says.
func (s *Service) fields(ctx context.Context, ref string) ([]field, error) {
	id, err := idOf(ctx, s.db.Read(), ref)
	if err != nil {
		return nil, err
	}
	rows, err := params(ctx, s.db.Read(), id)
	if err != nil {
		return nil, err
	}
	var out []field
	for _, r := range rows {
		f := field{Name: r.name, Value: r.plain.String, Secret: r.secret()}
		if f.Secret {
			v, err := s.vault(ctx)
			if err != nil {
				return nil, err
			}
			value, err := s.value(ctx, v, r)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.name, err)
			}
			f.Value = string(value)
			clear(value)
		}
		out = append(out, f)
	}
	return out, nil
}

// Save puts fields into a shared key, making it if there's none by that name.
// Whatever it had for that environment is replaced.
func (k *TeamKeys) Save(ctx context.Context, projectID, name, group, env string, fields []field, by By) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if env = Env(env); env == "" {
		return ErrWhichEnv
	}
	if len(fields) == 0 {
		return ErrNoParam
	}
	return k.again(ctx, func() error { return k.save(ctx, projectID, name, group, env, fields, by) })
}

func (k *TeamKeys) save(ctx context.Context, projectID, name, group, env string, fields []field, by By) error {
	if risky := riskyField(fields); risky != "" {
		return fmt.Errorf("%s: %w", risky, ErrRisky)
	}
	x, r, err := k.Find(ctx, projectID, name)
	what := Swapped
	if errors.Is(err, ErrNotFound) {
		x, what, err = Shared{ID: uuid.Must(uuid.NewV7()).String(), Name: name, Group: group}, Given, nil
	}
	if err != nil {
		return err
	}
	if x.Locked {
		return k.arrive(ctx, r)
	}
	if x.inside == nil {
		x.inside = content{}
	}
	if _, had := x.inside[env]; !had {
		what = Given
	}
	x.inside[env] = fields
	if err := k.write(ctx, r, x); err != nil {
		return err
	}
	return k.note(ctx, r, x, env, what, by)
}

// SaveParts is Save for what someone pasted.
func (k *TeamKeys) SaveParts(ctx context.Context, projectID, name, group, env string, parts []Part, by By) error {
	var fields []field
	for _, p := range parts {
		in := Input{Name: p.Name}
		if !p.Secret {
			in.Plain = p.Value
		}
		if err := in.check(); err != nil {
			return err
		}
		fields = append(fields, field{p.Name, p.Value, p.Secret})
	}
	return k.Save(ctx, projectID, name, group, env, fields, by)
}

// write locks a key and puts it on the server.
func (k *TeamKeys) write(ctx context.Context, r team.Repo, x Shared) error {
	id, ring, err := k.ring(ctx, r)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(x.inside)
	if err != nil {
		return err
	}
	defer clear(raw)
	box, err := ring.Seal(raw, lockedTo(r, x.ID))
	if err != nil {
		return err
	}
	_, err = k.team.Put(ctx, r, teamapi.Item{ID: x.ID, Kind: teamapi.KindKey, Rev: x.rev},
		teamapi.Key{Name: x.Name, Group: x.Group, Envs: envs(x.inside), Epoch: id, Box: box})
	return err
}

// Remove takes a shared key away from everyone.
func (k *TeamKeys) Remove(ctx context.Context, projectID, ref string, by By) error {
	x, r, err := k.Find(ctx, projectID, ref)
	if err != nil {
		return err
	}
	_, err = k.team.Put(ctx, r, teamapi.Item{ID: x.ID, Kind: teamapi.KindKey, Rev: x.rev, Gone: true}, struct{}{})
	return err
}

// TeamNoteKind marks inbox notes that are about using a shared key.
const TeamNoteKind = "team-key-use"

// teamNote is one waiting to be stored.
type teamNote struct {
	Kind, Project string
	Use           teamapi.Use
}

// note writes down what happened to a key, for everyone to see.
func (k *TeamKeys) note(ctx context.Context, r team.Repo, x Shared, env, what string, by By) error {
	u := teamapi.Use{Key: x.ID, Name: x.Name, Env: env, What: what, Agent: who(by.Agent), Note: by.Note, At: time.Now().UnixMilli()}
	if !k.own.db.ReadOnly() {
		return k.team.Queue(ctx, r, teamapi.Item{Kind: teamapi.KindUse}, u)
	}
	body, err := json.Marshal(teamNote{TeamNoteKind, r.ProjectID, u})
	if err != nil {
		return err
	}
	return inbox.Put(home.Inbox(), body)
}

// Take stores a use that was noted in a sandbox.
func (k *TeamKeys) Take(ctx context.Context, body []byte) error {
	var n teamNote
	if json.Unmarshal(body, &n) != nil {
		return inbox.Bad
	}
	r, err := k.team.Of(ctx, n.Project)
	if err != nil {
		return inbox.Bad
	}
	return k.team.Queue(ctx, r, teamapi.Item{Kind: teamapi.KindUse}, n.Use)
}
