package secret

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/teamapi"
)

// pick chooses an environment. Nobody gets production without asking for it.
func (x Shared) pick(env string) (string, error) {
	if x.Locked {
		return "", ErrNotYet
	}
	if env = Env(env); env != "" {
		if _, ok := x.inside[env]; !ok {
			return "", fmt.Errorf("%w; it has %s", ErrNoEnv, strings.Join(envs(x.inside), ", "))
		}
		return env, nil
	}
	if all := envs(x.inside); len(all) == 1 && all[0] != Prod {
		return all[0], nil
	}
	return "", fmt.Errorf("%w: %s", ErrWhichEnv, strings.Join(envs(x.inside), ", "))
}

// Run is Service.Run for a key the team shares.
func (k *TeamKeys) Run(ctx context.Context, projectID, ref, env string, by By, only, argv []string, stdout, stderr io.Writer) (int, error) {
	if len(argv) == 0 {
		return 0, errors.New("what should it run? memrc secret run <name> --note <what for> -- <command>")
	}
	x, r, err := k.Find(ctx, projectID, ref)
	if err != nil {
		return 0, err
	}
	if x.Locked {
		return 0, k.arrive(ctx, r)
	}
	if env, err = x.pick(env); err != nil {
		return 0, err
	}
	for _, name := range only {
		if !slices.ContainsFunc(x.inside[env], func(f field) bool { return f.Name == name }) {
			return 0, fmt.Errorf("%s: %w", name, ErrNoParam)
		}
	}
	// Whoever wrote this key isn't us, and its names become the command's
	// environment.
	if name := riskyField(x.inside[env]); name != "" {
		return 0, fmt.Errorf("%s: %w", name, ErrRisky)
	}
	var vars []string
	var values [][]byte
	defer func() { wipe(values) }()
	for _, f := range x.inside[env] {
		if len(only) > 0 && !slices.Contains(only, f.Name) {
			continue
		}
		vars = append(vars, f.Name+"="+f.Value)
		if f.Secret {
			values = append(values, []byte(f.Value))
		}
	}
	if by.Note, err = cleanNote(by.Note, values...); err != nil {
		return 0, err
	}
	// Written down first: a key must never be used without leaving a trace.
	if err := k.note(ctx, r, x, env, Used, by); err != nil {
		return 0, fmt.Errorf("%w (%v)", ErrUntraced, err)
	}
	return execute(argv, vars, values, stdout, stderr)
}

// Lend unlocks one value for as long as fn runs, and lets everyone know.
func (k *TeamKeys) Lend(ctx context.Context, projectID, ref, env, name string, by By, fn func(value []byte) error) error {
	x, r, err := k.Find(ctx, projectID, ref)
	if err != nil {
		return err
	}
	if env, err = x.pick(env); err != nil {
		return err
	}
	for _, f := range x.inside[env] {
		if f.Name != name {
			continue
		}
		if f.Secret {
			if err := k.note(ctx, r, x, env, Seen, by); err != nil {
				return fmt.Errorf("%w (%v)", ErrUntraced, err)
			}
		}
		value := []byte(f.Value)
		defer clear(value)
		return fn(value)
	}
	return ErrNoParam
}

// Replace changes one value for everyone.
func (k *TeamKeys) Replace(ctx context.Context, projectID, ref, env, name string, value []byte, by By) error {
	return k.again(ctx, func() error { return k.replace(ctx, projectID, ref, env, name, value, by) })
}

// again does something to a key. If a colleague was faster, it looks at what
// they did and tries once more.
func (k *TeamKeys) again(ctx context.Context, fn func() error) error {
	err := fn()
	for range 2 {
		if !teamapi.Is(err, "changed") {
			break
		}
		if _, err := k.team.Sync(ctx); err != nil {
			return err
		}
		err = fn()
	}
	return err
}

func (k *TeamKeys) replace(ctx context.Context, projectID, ref, env, name string, value []byte, by By) error {
	x, r, err := k.Find(ctx, projectID, ref)
	if err != nil {
		return err
	}
	if env, err = x.pick(env); err != nil {
		return err
	}
	i := slices.IndexFunc(x.inside[env], func(f field) bool { return f.Name == name })
	if i < 0 {
		return ErrNoParam
	}
	x.inside[env][i].Value = string(value)
	if err := k.write(ctx, r, x); err != nil {
		return err
	}
	return k.note(ctx, r, x, env, Swapped, by)
}

// SharedUse is a line in what became of a shared key.
type SharedUse struct {
	teamapi.Use
	Who string
}

// Uses is what became of a project's shared keys, newest first. ref picks one.
func (k *TeamKeys) Uses(ctx context.Context, r team.Repo, ref string) ([]SharedUse, error) {
	all, err := k.team.Items(ctx, r, teamapi.KindUse)
	if err != nil {
		return nil, err
	}
	names, err := k.team.Names(ctx, r.TeamID)
	if err != nil {
		return nil, err
	}
	var out []SharedUse
	for _, it := range all {
		u := SharedUse{Who: names[it.Author]}
		if json.Unmarshal(it.Data, &u.Use) == nil && (ref == "" || u.Key == ref || strings.EqualFold(u.Name, ref)) {
			out = append(out, u)
		}
	}
	slices.SortStableFunc(out, func(a, b SharedUse) int { return int(b.At - a.At) })
	return out, nil
}
