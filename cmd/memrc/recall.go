package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/run"
)

const (
	maxResults = 20
	// usualResults is how many a search shows unless told. A title is a line,
	// and the one that was wanted is often just past the first few.
	usualResults = 8
)

func recallCmd() *cobra.Command {
	var limit int
	var full bool
	c := &cobra.Command{
		Use: "recall <words>", Short: "Search the memories of every project", Args: cobra.MinimumNArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			return s.recall(ctx, strings.Join(args, " "), min(max(limit, 1), maxResults), full)
		}),
	}
	c.Flags().IntVarP(&limit, "number", "n", usualResults, "how many, up to 20")
	c.Flags().BoolVar(&full, "full", false, "print them in full")
	return c
}

func (s *session) recall(ctx context.Context, words string, limit int, full bool) error {
	here := ""
	if s.project != nil {
		here = s.project.ID
	}
	// One more than asked for, to know whether to say there are more.
	hits, err := s.Search.Find(ctx, words, here, limit+1)
	if err != nil {
		return err
	}
	more := len(hits) > limit
	if more {
		hits = hits[:limit]
	}
	var all []memory.Memory
	var ids []string
	for _, h := range hits {
		all, ids = append(all, h.Memory), append(ids, h.Memory.ID)
	}
	list, err := s.views(ctx, all)
	if err != nil {
		return err
	}
	if !full {
		ids = nil
		for i := range list {
			list[i].Body, list[i].Quote = "", ""
		}
	}
	if s.json {
		if err := printJSON(list); err != nil {
			return err
		}
	} else {
		printHits(list, full)
		if more && limit < maxResults {
			// Stopping at the first few is how the right one gets missed.
			fmt.Printf("More matched. See them: %s recall %q -n %d   Or search with other words.\n", myName(), words, maxResults)
		}
	}
	if err := s.Memories.MarkUsed(ctx, ids, s.reader()); !errors.Is(err, db.ErrBusy) {
		return err
	}
	return nil
}

func printHits(list []view, full bool) {
	if len(list) == 0 {
		fmt.Println("Nothing found. Try other words.")
		return
	}
	for i, v := range list {
		if full {
			if i > 0 {
				fmt.Println("\n────")
			}
			v.print()
			continue
		}
		fmt.Printf("%-6s %s  (%s)\n", v.ID, v.Title, v.where())
	}
	if !full {
		fmt.Printf("Read one with: %s show %s\n", myName(), list[0].ID)
	}
}

func indexCmd() *cobra.Command {
	return &cobra.Command{
		Use: "index", Short: "Show what a new session here would start with", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			b, err := s.Startup(ctx, s.project, myName())
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(map[string]any{"text": b.Text, "shown": b.Shown, "hidden": b.Hidden, "tokens": b.Tokens})
			}
			fmt.Print(b.Text)
			return nil
		}),
	}
}

// myName is how an agent should call memrc: plainly if that works, by its full
// path if not.
func myName() string {
	if _, err := exec.LookPath("memrc"); err == nil {
		return "memrc"
	}
	self, err := os.Executable()
	if err != nil {
		return "memrc"
	}
	if runtime.GOOS == "windows" {
		self = filepath.ToSlash(run.Plain(self)) // Git Bash and PowerShell both take these
		if strings.Contains(self, " ") {
			return `"` + self + `"`
		}
		return self
	}
	if strings.ContainsFunc(self, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("/._-+@", r)
	}) {
		return "'" + strings.ReplaceAll(self, "'", `'\''`) + "'"
	}
	return self
}
