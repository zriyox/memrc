package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/memory"
)

func setupCmd() *cobra.Command {
	var claudeDir string
	c := &cobra.Command{
		Use: "setup", Short: "Get memrc ready on this computer", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			if claudeDir != "" {
				dir, err := filepath.Abs(claudeDir)
				if err != nil {
					return err
				}
				if _, err := os.Stat(filepath.Join(dir, "projects")); err != nil {
					return fmt.Errorf("%s doesn't look like a Claude folder: %w", dir, err)
				}
				if err := s.Memories.AddClaudeDir(ctx, dir); err != nil {
					return err
				}
				if _, err := s.Sync(ctx); err != nil {
					return err
				}
			}
			return s.setup(ctx)
		}),
	}
	c.Flags().StringVar(&claudeDir, "claude-dir", "", "where Claude keeps its files, if memrc can't find it")
	return c
}

func (s *session) setup(ctx context.Context) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := s.Install(self); err != nil {
		return err
	}
	if err := s.Agents.Refresh(ctx); err != nil {
		return err
	}
	all, err := s.Memories.List(ctx, memory.Filter{})
	if err != nil {
		return err
	}
	dirs, err := s.Memories.ClaudeDirs(ctx)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		fmt.Println("Reading Claude's memories in", dir)
	}
	fmt.Printf("Memories ready: %d\n", len(all))
	if hint := s.PutOnPath(); hint != "" {
		fmt.Println(hint)
	}
	return nil
}

func exportCmd() *cobra.Command {
	return &cobra.Command{
		Use: "export", Short: "Write every memory as a Markdown file", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			n, err := s.Export(ctx)
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(map[string]any{"memories": n, "folder": s.ExportDir()})
			}
			fmt.Printf("%d memories in %s\n", n, s.ExportDir())
			return nil
		}),
	}
}

func doctorCmd() *cobra.Command {
	var fix bool
	c := &cobra.Command{
		Use: "doctor", Short: "Check that everything is all right", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			if fix {
				n, err := s.Memories.Reindex(ctx)
				if err != nil {
					return err
				}
				fmt.Fprintf(os.Stderr, "rebuilt the search index: %d memories\n", n)
			}
			findings, err := s.Doctor(ctx)
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(findings)
			}
			for _, f := range findings {
				mark := "✓"
				if !f.OK {
					mark = "✗"
				}
				fmt.Println(mark, f.Text)
			}
			return nil
		}),
	}
	c.Flags().BoolVar(&fix, "fix", false, "rebuild the search index")
	return c
}
