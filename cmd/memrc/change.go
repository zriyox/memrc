package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/core/memory"
)

// changeCmd is a command that does one thing to one memory.
func changeCmd(use, short, done string, do func(ctx context.Context, s *session, ref string) (int64, error)) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			id, err := do(ctx, s, args[0])
			if err != nil {
				return fmt.Errorf("%s: %w", args[0], err)
			}
			noteOwn(s.thread, id)
			return s.say(done, args[0])
		}),
	}
}

func archiveCmd() *cobra.Command {
	return changeCmd("archive <id>", "Put a memory away", "archived", func(ctx context.Context, s *session, ref string) (int64, error) {
		return s.Memories.Archive(ctx, ref, s.who())
	})
}

func restoreCmd() *cobra.Command {
	return changeCmd("restore <id>", "Bring an archived memory back", "restored", func(ctx context.Context, s *session, ref string) (int64, error) {
		return s.Memories.Restore(ctx, ref, s.who())
	})
}

func pinCmd(on bool) *cobra.Command {
	use, short, done := "pin", "Keep a memory in view in every session", "pinned"
	if !on {
		use, short, done = "unpin", "Stop keeping a memory in view", "unpinned"
	}
	return changeCmd(use+" <id>", short, done, func(ctx context.Context, s *session, ref string) (int64, error) {
		return s.Memories.Pin(ctx, ref, on, s.who())
	})
}

func scopeCmd() *cobra.Command {
	var global, here bool
	c := changeCmd("scope <id> --global|--project", "Say where a memory applies", "moved", func(ctx context.Context, s *session, ref string) (int64, error) {
		if global {
			return s.Memories.SetScope(ctx, ref, "", s.who())
		}
		if s.project == nil {
			return 0, memory.ErrNoProject
		}
		return s.Memories.SetScope(ctx, ref, s.project.ID, s.who())
	})
	c.Flags().BoolVar(&global, "global", false, "every project")
	c.Flags().BoolVar(&here, "project", false, "only this project")
	c.MarkFlagsOneRequired("global", "project")
	c.MarkFlagsMutuallyExclusive("global", "project")
	return c
}

func undoCmd() *cobra.Command {
	return &cobra.Command{
		Use: "undo <change>", Short: "Take back a change listed by memrc log", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			id, err := strconv.ParseInt(strings.TrimPrefix(args[0], "#"), 10, 64)
			if err != nil {
				return fmt.Errorf("%q isn't a change number; memrc log lists them", args[0])
			}
			done, err := s.Memories.Undo(ctx, id, s.who())
			if err != nil {
				return err
			}
			noteOwn(s.thread, done)
			if s.json {
				return printJSON(map[string]any{"status": "undone", "change": done})
			}
			fmt.Println("undone; to bring it back: memrc undo", done)
			return nil
		}),
	}
}

func logCmd() *cobra.Command {
	var limit int
	c := &cobra.Command{
		Use: "log", Short: "Show what changed", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			events, err := s.Events.List(ctx, limit)
			if err != nil {
				return err
			}
			lines := make([]logLine, 0, len(events))
			for _, e := range events {
				l, err := s.describe(ctx, e)
				if err != nil {
					return err
				}
				lines = append(lines, l)
			}
			if s.json {
				return printJSON(lines)
			}
			for _, l := range lines {
				l.print()
			}
			return nil
		}),
	}
	c.Flags().IntVarP(&limit, "number", "n", 20, "how many")
	return c
}

// logLine is an event as --json prints it.
type logLine struct {
	ID     int64  `json:"id"`
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Memory string `json:"memory,omitempty"`
	Title  string `json:"title,omitempty"`
	Actor  string `json:"actor"`
	Note   string `json:"note,omitempty"`
	UndoOf int64  `json:"undo_of,omitempty"`
	Undone bool   `json:"undone"`
}

func (s *session) describe(ctx context.Context, e event.Event) (logLine, error) {
	l := logLine{
		ID: e.ID, At: time.UnixMilli(e.At).Format(time.RFC3339), Kind: e.Kind, Actor: e.Actor,
		Note: e.Note, UndoOf: e.UndoOf, Undone: e.UndoneBy != 0,
	}
	if e.MemoryID == "" {
		return l, nil
	}
	m, err := s.Memories.Get(ctx, e.MemoryID)
	l.Memory, l.Title = m.Ref(), m.Title
	return l, err
}

func (l logLine) print() {
	what := l.Memory + "  " + l.Title
	switch {
	case strings.HasPrefix(l.Kind, "key_"):
		what = l.Note
	case l.Memory == "":
		what = l.Note + " memories"
	}
	if l.UndoOf != 0 {
		what = fmt.Sprintf("#%d  %s", l.UndoOf, what)
	}
	if l.Undone {
		what += "  (undone)"
	}
	fmt.Printf("#%-5d %s  %-11s %s  by %s\n", l.ID, strings.Replace(l.At[5:16], "T", " ", 1), l.Kind, what, l.Actor)
}
