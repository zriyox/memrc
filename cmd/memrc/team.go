package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/gitinfo"
	"github.com/zriyox/memrc/internal/teamapi"
)

// share gives what was just saved to the team. It's saved either way, so not
// being able to is no error.
func (s *session) share(ctx context.Context, r memory.AddResult, wide bool) error {
	wide, err := s.ShareMemory(ctx, r.Memory.ID, s.dir, wide)
	if err != nil {
		if !s.json {
			fmt.Printf("saved %s, for the user only: %v\n", r.Memory.Ref(), err)
			return nil
		}
		return printJSON(map[string]string{"status": r.Status, "id": r.Memory.Ref(), "team": "", "why": err.Error()})
	}
	with, words := memory.ForProject, "colleagues on this project"
	if wide {
		with, words = memory.ForTeam, "the whole team"
	}
	if s.json {
		return printJSON(map[string]string{"status": r.Status, "id": r.Memory.Ref(), "team": with})
	}
	fmt.Printf("saved %s, shared with %s\n", r.Memory.Ref(), words)
	return nil
}

func shareCmd() *cobra.Command {
	var wide bool
	c := &cobra.Command{
		Use: "share <id>", Short: "Share a memory with colleagues", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			if _, err := s.ShareMemory(ctx, args[0], s.dir, wide); err != nil {
				return fmt.Errorf("%s: %w", args[0], err)
			}
			return s.say("shared", args[0])
		}),
	}
	c.Flags().BoolVar(&wide, "global", false, "with the whole team")
	return c
}

func unshareCmd() *cobra.Command {
	return changeCmd("unshare <id>", "Stop sharing a memory", "yours again:", func(ctx context.Context, s *session, ref string) (int64, error) {
		return 0, s.Team.Unshare(ctx, ref)
	})
}

func teamCmd() *cobra.Command {
	c := &cobra.Command{Use: "team", Short: "Share memories with colleagues", Args: cobra.NoArgs, RunE: with(func(ctx context.Context, s *session, _ []string) error { return s.teamStatus(ctx) })}
	c.AddCommand(teamJoinCmd(), teamLeaveCmd(), teamBindCmd(), teamUnbindCmd())
	return c
}

func teamJoinCmd() *cobra.Command {
	var name, note string
	c := &cobra.Command{
		Use: "join <address>", Short: "Join the team at an address", Args: cobra.ExactArgs(1),
		Long: "Join the team at an address. If it takes a password, set MEMRC_PASSWORD.",
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			if name == "" {
				name = s.myName(ctx)
			}
			t, err := s.Team.Join(ctx, args[0], name, note, os.Getenv("MEMRC_PASSWORD"))
			if err != nil {
				return err
			}
			all, err := s.Projects.List(ctx)
			if err != nil {
				return err
			}
			if err := s.bindKnown(ctx, t, all); err != nil {
				return err
			}
			if _, err := s.Team.Sync(ctx); err != nil {
				return err
			}
			return s.teamStatus(ctx)
		}),
	}
	c.Flags().StringVar(&name, "name", "", "your name; the one in your commits if you leave it out")
	c.Flags().StringVar(&note, "note", "", "what the team calls you")
	return c
}

// myName is what git calls the user, or else the computer.
func (s *session) myName(ctx context.Context) string {
	if n := gitinfo.Name(ctx, s.dir); n != "" {
		return n
	}
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "someone"
}

// bindKnown shares the projects that colleagues share already.
func (s *session) bindKnown(ctx context.Context, t team.Team, all []project.Project) error {
	var here []project.Project
	for _, p := range all {
		if _, err := os.Stat(p.Root); p.Root != "" && err == nil {
			here = append(here, p)
		}
	}
	choices, err := s.Team.Choices(ctx, func(in teamapi.Known) (out teamapi.KnownRepos, err error) {
		return out, s.Team.Ask(ctx, t.ID, "POST", "/v1/known", in, &out)
	}, here)
	if err != nil {
		return err
	}
	for _, c := range choices {
		if c.Known {
			if err := s.Team.Bind(ctx, t.ID, c.Project); err != nil && !errors.Is(err, team.ErrTaken) {
				return err
			}
		}
	}
	return nil
}

// theTeam is the one that's meant: the only one, or the one named.
func (s *session) theTeam(ctx context.Context, url string) (team.Team, error) {
	all, err := s.Team.Teams(ctx)
	if err != nil {
		return team.Team{}, err
	}
	for _, t := range all {
		if t.URL == url || url == "" && len(all) == 1 {
			return t, nil
		}
	}
	if len(all) > 1 && url == "" {
		return team.Team{}, errors.New("you're in several teams; say which with --team and its address")
	}
	return team.Team{}, team.ErrNoTeam
}

func teamLeaveCmd() *cobra.Command {
	var url string
	c := &cobra.Command{
		Use: "leave", Short: "Leave a team; what you wrote stays yours", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			t, err := s.theTeam(ctx, url)
			if err != nil {
				return err
			}
			if err := s.Team.Leave(ctx, t.ID); err != nil {
				return err
			}
			return s.say("left", t.URL)
		}),
	}
	c.Flags().StringVar(&url, "team", "", "its address, if you're in several")
	return c
}

func teamBindCmd() *cobra.Command {
	var url string
	c := &cobra.Command{
		Use: "add", Short: "Share the project in this folder", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			t, err := s.theTeam(ctx, url)
			if err != nil {
				return err
			}
			if s.project == nil {
				return memory.ErrNoProject
			}
			if err := s.Team.Bind(ctx, t.ID, *s.project); err != nil {
				return err
			}
			return s.say("shared", s.project.Name)
		}),
	}
	c.Flags().StringVar(&url, "team", "", "its address, if you're in several")
	return c
}

func teamUnbindCmd() *cobra.Command {
	return &cobra.Command{
		Use: "remove", Short: "Stop sharing the project in this folder", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			if s.project == nil {
				return memory.ErrNoProject
			}
			if err := s.Team.Unbind(ctx, s.project.ID); err != nil {
				return err
			}
			return s.say("not shared any more:", s.project.Name)
		}),
	}
}

func (s *session) teamStatus(ctx context.Context) error {
	teams, err := s.Team.Teams(ctx)
	if err != nil {
		return err
	}
	repos, err := s.Team.Repos(ctx)
	if err != nil {
		return err
	}
	if s.json {
		type row struct {
			URL   string   `json:"url"`
			Repos []string `json:"repos"`
		}
		out := []row{}
		for _, t := range teams {
			x := row{URL: t.URL, Repos: []string{}}
			for _, r := range repos {
				if r.TeamID == t.ID {
					x.Repos = append(x.Repos, r.Name)
				}
			}
			out = append(out, x)
		}
		return printJSON(out)
	}
	if len(teams) == 0 {
		fmt.Println("You're not in a team. Join one with: memrc team join <address>")
	}
	for _, t := range teams {
		fmt.Println("In the team at", t.URL)
		n := 0
		for _, r := range repos {
			if r.TeamID == t.ID {
				fmt.Println("  shares", r.Name)
				n++
			}
		}
		if n == 0 {
			fmt.Println("  shares nothing yet; in a project, run: memrc team add")
		}
	}
	return nil
}
