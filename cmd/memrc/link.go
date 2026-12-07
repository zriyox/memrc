package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/agent"
)

func linkCmd() *cobra.Command {
	return switchCmd("link <codex|claude|gemini>", "Let memrc manage an agent's memory", true)
}

func unlinkCmd() *cobra.Command {
	return switchCmd("unlink <codex|claude|gemini>", "Give an agent its own memory back", false)
}

func switchCmd(use, short string, on bool) *cobra.Command {
	var dry, yes bool
	c := &cobra.Command{
		Use: use, Short: short, Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			p, err := s.Agents.Plan(ctx, args[0], on)
			if err != nil {
				return err
			}
			if s.json && dry {
				return printJSON(p.Changes)
			}
			for _, c := range p.Changes {
				fmt.Println("-", sentence(c, on))
			}
			if len(p.Changes) == 0 {
				fmt.Println("Nothing to change.")
			}
			if dry {
				return nil
			}
			if len(p.Changes) > 0 && !yes && !agreed() {
				return errors.New("nothing was changed")
			}
			if err := s.Agents.Apply(ctx, p.Token); err != nil {
				return err
			}
			return s.afterSwitch(ctx, args[0], on)
		}),
	}
	c.Flags().BoolVar(&dry, "dry-run", false, "only say what would change")
	c.Flags().BoolVar(&yes, "yes", false, "don't ask")
	return c
}

func (s *session) afterSwitch(ctx context.Context, id string, on bool) error {
	if !on {
		fmt.Println("Done. Sessions that are already open keep going as they are.")
		return nil
	}
	n, err := s.Agents.Import(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		fmt.Printf("Brought in %d things it already remembered.\n", n)
	}
	if id == "codex" {
		fmt.Println("One more step: in Codex, type /hooks and approve the two from memrc. Then run: memrc check codex")
	} else {
		fmt.Println("Done. Open a new session to use it.")
	}
	return nil
}

// agreed asks for a yes. Without someone at the keyboard the answer is no.
func agreed() bool {
	if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		fmt.Fprintln(os.Stderr, "Add --yes to go ahead.")
		return false
	}
	fmt.Print("Go ahead? [y/N] ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(line), "y")
}

// sentence says what a change does.
func sentence(c agent.Change, on bool) string {
	switch {
	case c.Kind == "memories":
		return fmt.Sprintf("add %s new memories to Claude's folder as new files", c.After)
	case c.Kind == "hook" && on:
		return fmt.Sprintf("%s: add a %s hook", c.File, c.Key)
	case c.Kind == "hook":
		return fmt.Sprintf("%s: remove the %s hook", c.File, c.Key)
	case c.Kind == "hooks" && on:
		return c.File + ": add two hooks"
	case c.Kind == "hooks":
		return c.File + ": remove our hooks"
	case c.Kind == "note" && on:
		return c.File + ": add a few lines about memory"
	case c.Kind == "note":
		return c.File + ": remove our lines"
	case c.Kind == "file" && on:
		return "create " + c.File
	case c.Kind == "file":
		return "remove " + c.File
	case c.After == "":
		return fmt.Sprintf("%s: remove %s", c.File, c.Key)
	}
	return fmt.Sprintf("%s: set %s to %s", c.File, c.Key, c.After)
}

func checkCmd() *cobra.Command {
	return &cobra.Command{
		Use: "check <codex|claude|gemini>", Short: "See whether an agent really uses memrc", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			results, err := s.Agents.Check(ctx, args[0])
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(results)
			}
			marks := map[string]string{agent.OK: "✓", agent.Bad: "✗", agent.Skip: "–"}
			names := map[string]string{agent.CheckConfig: "settings", agent.CheckTrust: "hooks approved", agent.CheckHook: "hook runs", agent.CheckStore: "reads and writes"}
			bad := false
			for _, r := range results {
				fmt.Println(strings.TrimSpace(fmt.Sprintf("%s %s  %s", marks[r.Outcome], names[r.What], r.Detail)))
				bad = bad || r.Outcome == agent.Bad
			}
			if bad {
				return errors.New("not working yet")
			}
			return nil
		}),
	}
}
