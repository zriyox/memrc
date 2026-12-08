package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/gitinfo"
)

func docCmd() *cobra.Command {
	c := &cobra.Command{Use: "doc", Short: "What the team wrote about this project", Args: cobra.NoArgs, RunE: with(func(ctx context.Context, s *session, _ []string) error { return s.listDocs(ctx) })}
	c.AddCommand(docShowCmd(), docSaveCmd())
	return c
}

// docView is a document in JSON.
type docView struct {
	Title string `json:"title"`
	Map   bool   `json:"map"`
	By    string `json:"by"`
	Code  string `json:"code,omitempty"` // how it compares with the code
	Body  string `json:"body,omitempty"`
}

func (s *session) docView(ctx context.Context, d team.Doc, top string) docView {
	return docView{Title: d.Title, Map: d.Map, By: d.Who, Code: s.Team.Label(ctx, d, top).Label()}
}

func (s *session) listDocs(ctx context.Context) error {
	all, err := s.Pages(ctx, s.dir)
	if err != nil {
		return err
	}
	top, out := gitinfo.Top(ctx, s.dir), []docView{}
	for _, d := range all {
		out = append(out, s.docView(ctx, d, top))
	}
	if s.json {
		return printJSON(out)
	}
	if len(out) == 0 {
		fmt.Println("Nothing yet.")
	}
	for _, v := range out {
		kind := "doc"
		if v.Map {
			kind = "map"
		}
		fmt.Println(strings.TrimSpace(fmt.Sprintf("%s  %s (%s) %s", kind, v.Title, v.By, v.Code)))
	}
	return nil
}

func docShowCmd() *cobra.Command {
	return &cobra.Command{
		Use: "show <title>", Short: "Read a document, or a page of the code map", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			all, err := s.Pages(ctx, s.dir)
			if err != nil {
				return err
			}
			found := titled(all, args[0])
			if len(found) == 0 {
				return fmt.Errorf("%s: %w", args[0], team.ErrNoDoc)
			}
			top, out := gitinfo.Top(ctx, s.dir), []docView{}
			for _, d := range found {
				v := s.docView(ctx, d, top)
				v.Body = d.Body
				out = append(out, v)
			}
			if s.json {
				return printJSON(out)
			}
			for i, v := range out {
				if i > 0 {
					fmt.Println("\n────")
				}
				fmt.Printf("%s (%s)\n", v.Title, v.By)
				if v.Code != "" {
					fmt.Println(v.Code)
				}
				fmt.Printf("\n%s\n", v.Body)
			}
			return nil
		}),
	}
}

// titled finds documents by their title, or a part of it.
func titled(all []team.Doc, title string) (found []team.Doc) {
	want := strings.ToLower(strings.TrimSpace(title))
	for _, d := range all {
		if strings.ToLower(d.Title) == want {
			found = append(found, d)
		}
	}
	for _, d := range all {
		if len(found) == 0 && want != "" && strings.Contains(strings.ToLower(d.Title), want) {
			return []team.Doc{d}
		}
	}
	return found
}

func docSaveCmd() *cobra.Command {
	var p team.Page
	c := &cobra.Command{
		Use: "save <title>", Short: "Write a document for the team, or replace it", Args: cobra.ExactArgs(1),
		Long: "Write a document for the team, or replace it.\n\nWith --map, it's a page of the code map: one module, what it's for, which `path/files.go` and `functions()` do what, and what to watch out for. They have to be in the code.",
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			if p.Body == "-" {
				body, err := io.ReadAll(os.Stdin)
				if err != nil {
					return err
				}
				p.Body = string(body)
			}
			p.Title, p.Agent = args[0], s.agent
			waits, err := s.WritePage(ctx, s.dir, p)
			if err != nil {
				return err
			}
			if waits && !s.json {
				fmt.Println("saved; the team gets it once this sandbox is done")
				return nil
			}
			return s.say("saved", args[0])
		}),
	}
	c.Flags().StringVar(&p.Body, "body", "", `the text, in Markdown; "-" reads it from standard input`)
	c.Flags().BoolVar(&p.Map, "map", false, "it's a page of the code map")
	c.MarkFlagRequired("body")
	return c
}
