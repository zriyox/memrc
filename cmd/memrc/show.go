package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/db"
)

func showCmd() *cobra.Command {
	return &cobra.Command{
		Use: "show <id>...", Short: "Read memories in full", Args: cobra.MinimumNArgs(1),
		RunE: with(func(ctx context.Context, s *session, refs []string) error {
			var all []memory.Memory
			var ids []string
			for _, ref := range refs {
				m, err := s.Memories.Get(ctx, ref)
				if err != nil {
					return fmt.Errorf("%s: %w", ref, err)
				}
				all, ids = append(all, m), append(ids, m.ID)
			}
			list, err := s.views(ctx, all)
			if err != nil {
				return err
			}
			for i, m := range all {
				if list[i].By, list[i].Code, err = s.About(ctx, m, s.dir); err != nil {
					return err
				}
			}
			if s.json {
				if err := printJSON(list); err != nil {
					return err
				}
			} else {
				for i, v := range list {
					if i > 0 {
						fmt.Println("\n────")
					}
					v.print()
				}
			}
			// Not being able to count a read is no reason to fail one.
			if err := s.Memories.MarkUsed(ctx, ids, s.reader()); !errors.Is(err, db.ErrBusy) {
				return err
			}
			return nil
		}),
	}
}

func (v view) print() {
	fmt.Printf("%s  %s\n", v.ID, v.Title)
	about := []string{v.where(), v.Kind, v.UpdatedAt[:10]}
	if v.State == memory.Archived {
		about = append(about, "archived")
	}
	if v.By != "" {
		about = append(about, "shared, by "+v.By)
	}
	fmt.Println(strings.Join(about, " · "))
	if v.Code != "" {
		fmt.Println(v.Code)
	}
	for _, part := range []string{v.Summary, v.Body} {
		if part != "" && part != v.Title {
			fmt.Printf("\n%s\n", part)
		}
	}
	if v.Quote != "" {
		fmt.Printf("\n> %s\n", strings.ReplaceAll(v.Quote, "\n", "\n> "))
	}
}

func listCmd() *cobra.Command {
	var everything, global, archived bool
	c := &cobra.Command{
		Use: "list", Short: "List memories for this project and global ones", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			f := memory.Filter{Archived: archived, Global: global || (s.project == nil && !everything)}
			if s.project != nil && !everything {
				f.ProjectID = s.project.ID
				// A sandbox can't register a folder it's the first to see.
				f.Global = f.Global || f.ProjectID == ""
			}
			all, err := s.Memories.List(ctx, f)
			if err != nil {
				return err
			}
			list, err := s.views(ctx, all)
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(list)
			}
			for _, v := range list {
				fmt.Printf("%-6s %s  (%s)\n", v.ID, v.Title, v.where())
			}
			return nil
		}),
	}
	c.Flags().BoolVar(&everything, "all", false, "every project")
	c.Flags().BoolVar(&global, "global", false, "only global ones")
	c.Flags().BoolVar(&archived, "archived", false, "archived ones instead")
	return c
}

// reader is whoever is running us, and where.
func (s *session) reader() memory.Reader {
	r := memory.Reader{Agent: s.who()}
	if s.project != nil {
		r.Project = s.project.Name
	}
	return r
}
