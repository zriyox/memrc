package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/memory"
)

func addCmd() *cobra.Command {
	var d memory.Draft
	var mode memory.AddMode
	var share bool
	c := &cobra.Command{
		Use: "add --title <one line>", Short: "Save a memory", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			if d.Body == "-" {
				body, err := io.ReadAll(os.Stdin)
				if err != nil {
					return err
				}
				d.Body = string(body)
			}
			if share {
				d.Team = memory.ForProject
				if d.Global {
					d.Team, d.Global = memory.ForTeam, false
				}
			}
			return s.add(ctx, d, mode)
		}),
	}
	f := c.Flags()
	f.StringVar(&d.Title, "title", "", fmt.Sprintf("one line, up to %d characters, also required for updates", memory.MaxTitle))
	f.StringVar(&d.Summary, "summary", "", "one sentence more")
	f.StringVar(&d.Body, "body", "", fmt.Sprintf(`up to %d characters; "-" reads from standard input`, memory.MaxBody))
	f.StringVar(&d.Quote, "quote", "", "what the user said, word for word")
	f.StringVar(&d.Kind, "kind", "", "feedback, project, reference or user")
	f.BoolVar(&d.Global, "global", false, "for every project")
	f.BoolVar(&share, "team", false, "for colleagues who work on this project, too; all of them with --global")
	f.StringVar(&mode.Update, "update", "", "change this memory instead of adding one")
	f.BoolVar(&mode.ForceNew, "new", false, "add it even if something similar exists")
	f.BoolVar(&mode.NotSecret, "not-secret", false, "it looks like a key but isn't one")
	c.MarkFlagRequired("title")
	c.MarkFlagsMutuallyExclusive("update", "new")
	c.MarkFlagsMutuallyExclusive("update", "global") // moving one is what scope is for
	return c
}

func (s *session) add(ctx context.Context, d memory.Draft, mode memory.AddMode) error {
	d.Agent, d.Thread, d.Dir = s.agent, s.thread, s.dir
	if s.project != nil {
		d.ProjectID = s.project.ID
	} else if !d.Global && mode.Update == "" {
		return memory.ErrNoProject
	}
	r, err := s.Memories.Add(ctx, d, mode)
	if err != nil {
		return err
	}
	noteOwn(s.thread, r.EventID)
	if d.Team != "" && r.Memory.ID != "" {
		return s.share(ctx, r, d.Team == memory.ForTeam)
	}
	switch r.Status {
	case memory.Created:
		if !s.json && r.Memory.State == memory.Demand {
			fmt.Printf("saved %s (on-demand only: %d saved in this session; skip per-commit test or benchmark progress, and --update or archive superseded notes)\n",
				r.Memory.Ref(), r.SessionCount)
			return nil
		}
		return s.say("saved", r.Memory.Ref())
	case memory.Updated:
		return s.say("updated", r.Memory.Ref())
	case memory.Same:
		return s.say("already have", r.Memory.Ref())
	case memory.Queued:
		if s.json {
			return printJSON(map[string]string{"status": memory.Queued})
		}
		fmt.Println("saved; memrc stores it once this sandbox is done")
		return nil
	}
	if err := s.askSimilar(ctx, r.Similar); err != nil {
		return err
	}
	return errSimilar
}

func (s *session) askSimilar(ctx context.Context, similar []memory.Memory) error {
	list, err := s.views(ctx, similar)
	if err != nil {
		return err
	}
	if s.json {
		return printJSON(map[string]any{"status": "similar", "similar": list})
	}
	fmt.Println("NOT saved yet. Similar:")
	for _, v := range list {
		fmt.Printf("  %s  %s  (%s)\n", v.ID, v.Title, v.where())
	}
	if len(similar) == 1 && similar[0].ProjectID != "" {
		fmt.Printf("Read it first. Same fact and scope? Rerun with --title and --update %s. Otherwise add --new.\n", list[0].ID)
	} else {
		fmt.Println("Check the content and scope first. For the same fact, rerun with --title and --update followed by the matching ID, without --global. For a distinct fact, use --new.")
	}
	return nil
}
