package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/secret"
	"github.com/zriyox/memrc/core/team"
)

// errOnlyUsers keeps agents from deciding what others get to use.
var errOnlyUsers = errors.New("only the user can decide that; ask them to run it, or to do it in the memrc app")

// runWithKey uses the user's own key by that name, or else the team's. Naming an
// environment means the team's.
func (s *session) runWithKey(ctx context.Context, name, env string, by secret.By, only, argv []string) (int, error) {
	if env == "" {
		code, err := s.Secrets.Run(ctx, name, by, only, argv, os.Stdout, os.Stderr)
		if !errors.Is(err, secret.ErrNotFound) || s.project == nil {
			return code, err
		}
	}
	if s.project == nil {
		return 0, memory.ErrNoProject
	}
	s.catchUp(ctx) // someone may just have replaced it
	code, err := s.TeamKeys.Run(ctx, s.project.ID, name, env, by, only, argv, os.Stdout, os.Stderr)
	if errors.Is(err, team.ErrNone) && env == "" {
		err = secret.ErrNotFound
	}
	return code, err
}

// catchUp syncs with the team if it can.
func (s *session) catchUp(ctx context.Context) {
	if err := s.CatchUp(ctx, nil); err != nil {
		logRun("memrc team", 0, err)
	}
}

// teamKeys are the ones that come with this project, if any.
func (s *session) teamKeys(ctx context.Context) ([]secret.Shared, error) {
	if s.project == nil {
		return nil, nil
	}
	all, err := s.TeamKeys.List(ctx, s.project.ID)
	if errors.Is(err, team.ErrNone) {
		return nil, nil
	}
	return all, err
}

func (s *session) printTeamKeys(ctx context.Context, words []string) error {
	all, err := s.teamKeys(ctx)
	if err != nil {
		return err
	}
	for _, x := range all {
		line := teamKeyLine(x)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(strings.ToLower(line), strings.ToLower(w)) }) {
			fmt.Println(line)
		}
	}
	return nil
}

func teamKeyLine(x secret.Shared) string {
	var parts []string
	for _, e := range x.Envs {
		var names []string
		for _, p := range e.Params {
			names = append(names, p.Name)
		}
		parts = append(parts, strings.TrimSpace("--env "+e.Name+" "+strings.Join(names, ", ")))
	}
	s := x.Name + " (the team's): " + strings.Join(parts, " | ")
	if x.Locked {
		s += " | opens once a colleague's memrc is on"
	}
	return s
}

func (s *session) traceTeamKey(ctx context.Context, name string) error {
	r, err := s.Team.Of(ctx, s.project.ID)
	if errors.Is(err, team.ErrNone) {
		return secret.ErrNotFound
	}
	if err != nil {
		return err
	}
	all, err := s.TeamKeys.Uses(ctx, r, name)
	if err != nil {
		return err
	}
	if s.json {
		return printJSON(all)
	}
	for _, u := range all {
		fmt.Printf("%s  %s, %s  %s %s  %s\n", time.UnixMilli(u.At).Format("01-02 15:04"), u.Who, u.Agent, u.What, u.Env, u.Note)
	}
	return nil
}

func secretShareCmd() *cobra.Command {
	var env, as string
	c := &cobra.Command{
		Use: "share <name> --env <dev, test or prod>", Short: "Share a key with colleagues on this project", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			if s.agent != "" {
				return errOnlyUsers
			}
			if s.project == nil {
				return memory.ErrNoProject
			}
			x, err := s.Secrets.Get(ctx, args[0])
			if err != nil {
				return err
			}
			if as == "" {
				as = x.Name
			}
			if err := s.TeamKeys.Share(ctx, s.project.ID, x.ID, as, x.Group(), env, s.by("")); err != nil {
				return err
			}
			return s.say("shared", as)
		}),
	}
	c.Flags().StringVar(&env, "env", "", "what it's for: dev, test or prod")
	c.Flags().StringVar(&as, "as", "", "what the team calls it")
	return c
}
