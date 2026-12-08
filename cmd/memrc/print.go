package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/home"
)

// view is a memory as --json prints it.
type view struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	Body      string `json:"body,omitempty"`
	Quote     string `json:"quote,omitempty"`
	Kind      string `json:"kind"`
	Project   string `json:"project"` // empty means global
	State     string `json:"state"`
	Pinned    bool   `json:"pinned"`
	Agent     string `json:"agent,omitempty"`
	Uses      int64  `json:"uses"`
	UpdatedAt string `json:"updated_at"`
	By        string `json:"by,omitempty"`   // who in the team wrote it
	Code      string `json:"code,omitempty"` // how it compares with the code
}

// views fills in project names.
func (s *session) views(ctx context.Context, all []memory.Memory) ([]view, error) {
	projects, err := s.Projects.List(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, p := range projects {
		names[p.ID] = p.Name
	}
	out := make([]view, 0, len(all))
	for _, m := range all {
		out = append(out, view{
			ID: m.Ref(), Title: m.Title, Summary: m.Summary, Body: m.Body, Quote: m.Quote, Kind: m.Kind,
			Project: names[m.ProjectID], State: m.State, Pinned: m.Pinned, Agent: m.Agent, Uses: m.Uses,
			UpdatedAt: time.UnixMilli(m.UpdatedAt).Format(time.RFC3339),
		})
	}
	return out, nil
}

// where is the project's name, or "global".
func (v view) where() string {
	if v.Project == "" {
		return "global"
	}
	return v.Project
}

func printJSON(v any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

// say prints one short result, as text or JSON.
func (s *session) say(status, ref string) error {
	if s.json {
		return printJSON(map[string]string{"status": status, "id": ref})
	}
	fmt.Println(status, ref)
	return nil
}

const logLimit = 1 << 20

// logRun notes that a command ran. Nothing it was given or printed goes in.
func logRun(command string, took time.Duration, err error) {
	result := "ok"
	if err != nil {
		result = err.Error()
	}
	logNote(command, took, result)
}

// logNote writes one line to the log, whatever it says.
func logNote(command string, took time.Duration, result string) {
	// Asking for help shouldn't create anything, so the home folder must exist.
	if _, statErr := os.Stat(home.Dir()); statErr != nil {
		return
	}
	path := filepath.Join(home.Dir(), "log", "memrc.log")
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	if info, statErr := os.Stat(path); statErr == nil && info.Size() > logLimit {
		os.Rename(path, path+".old")
	}
	f, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if openErr != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t%s\t%dms\t%s\n", time.Now().Format(time.RFC3339), command, took.Milliseconds(), result)
}
