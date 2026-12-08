package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/secret"
	"github.com/zriyox/memrc/internal/chats"
	"github.com/zriyox/memrc/internal/home"
)

func secretCmd() *cobra.Command {
	c := &cobra.Command{Use: "secret", Short: "Keep and use keys"}
	c.AddCommand(secretSaveCmd(), secretRunCmd(), secretListCmd(), secretTraceCmd(), secretReplaceCmd(), secretRevertCmd(),
		secretRenameCmd(), secretDeleteCmd(), secretScanCmd(), secretCheckCmd(), secretShareCmd(), secretAllowCmd())
	return c
}

func secretSaveCmd() *cobra.Command {
	var params []string
	var note string
	c := &cobra.Command{
		Use: "save <name> --param NAME=@k1 --note <why>", Short: "Save a key and what it's called", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			inputs, err := parseParams(params, os.Stdin)
			if err != nil {
				return err
			}
			x, err := s.Secrets.Save(ctx, args[0], inputs, s.by(note))
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(secretView(x))
			}
			fmt.Printf("saved %s: %s\n", x.Name, describeParams(x))
			return nil
		}),
	}
	c.Flags().StringArrayVar(&params, "param", nil, "NAME=@k1 for a key memrc noticed, NAME=- to read one from standard input, NAME=text for something that isn't secret")
	c.Flags().StringVar(&note, "note", "", "what it's for")
	return c
}

func parseParams(params []string, stdin io.Reader) ([]secret.Input, error) {
	var out []secret.Input
	for _, p := range params {
		name, value, ok := strings.Cut(p, "=")
		if !ok {
			return nil, fmt.Errorf("--param needs NAME=value, not %q", name)
		}
		in := secret.Input{Name: name}
		switch {
		case value == "-":
			raw, err := io.ReadAll(io.LimitReader(stdin, 64<<10))
			if err != nil {
				return nil, err
			}
			if in.Value = bytes.TrimSpace(raw); len(in.Value) == 0 {
				return nil, fmt.Errorf("%s: nothing came in on standard input", name)
			}
		case strings.HasPrefix(value, "@"):
			id, err := guessID(value[1:])
			if err != nil {
				return nil, err
			}
			in.Guess = id
		default:
			in.Plain = value
		}
		out = append(out, in)
	}
	return out, nil
}

func guessID(ref string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(ref, "k"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("@%s isn't one of memrc's; they look like @k1", ref)
	}
	return id, nil
}

func describeParams(x secret.Secret) string {
	var out []string
	for _, p := range x.Params {
		d := p.Name
		if p.Secret {
			d += " (secret)"
		}
		if len(p.Shared) > 0 {
			d += " same as " + strings.Join(p.Shared, ", ")
		}
		out = append(out, d)
	}
	return strings.Join(out, ", ")
}

// by is whoever is running us, and where.
func (s *session) by(note string) secret.By {
	b := secret.By{Agent: s.agent, Note: note}
	if s.project != nil {
		b.Project = s.project.Name
	}
	return b
}

func secretRunCmd() *cobra.Command {
	var note, env string
	var only []string
	c := &cobra.Command{
		Use: "run <name> --note <what for> -- <command>", Short: "Run a command that needs a key", Args: cobra.MinimumNArgs(2),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			code, err := s.runWithKey(ctx, args[0], env, s.by(note), only, args[1:])
			if err == nil && code != 0 {
				err = exitCode(code)
			}
			return err
		}),
	}
	c.Flags().StringVar(&note, "note", "", "what it's for")
	c.Flags().StringArrayVar(&only, "param", nil, "hand over only this parameter; can be repeated")
	c.Flags().StringVar(&env, "env", "", "which environment, for a key the team shares: dev, test or prod")
	return c
}

// keyView is a key as --json prints it. There's no field for its value.
type keyView struct {
	Name   string      `json:"name"`
	Params []paramView `json:"params"`
	Agents []string    `json:"agents"`
	LastAt string      `json:"last_at,omitempty"`
}

type paramView struct {
	Name   string   `json:"name"`
	Secret bool     `json:"secret"`
	Plain  string   `json:"plain,omitempty"`
	Shared []string `json:"same_as,omitempty"`
}

func secretView(x secret.Secret) keyView {
	v := keyView{Name: x.Name, Agents: x.Agents}
	if x.LastAt > 0 {
		v.LastAt = time.UnixMilli(x.LastAt).Format(time.RFC3339)
	}
	for _, p := range x.Params {
		v.Params = append(v.Params, paramView(p))
	}
	return v
}

func secretListCmd() *cobra.Command {
	return &cobra.Command{
		Use: "list [words]", Short: "List keys and what they're for, but not what they say",
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			all, err := s.Secrets.List(ctx)
			if err != nil {
				return err
			}
			all = slices.DeleteFunc(all, func(x secret.Secret) bool {
				line := keyLine(x) + " " + strings.Join(x.Kinds(), " ")
				for _, p := range x.Params { // people remember an address better than a name
					line += " " + p.Plain
				}
				line = strings.ToLower(line)
				return slices.ContainsFunc(args, func(w string) bool { return !strings.Contains(line, strings.ToLower(w)) })
			})
			if s.json {
				list := []keyView{}
				for _, x := range all {
					list = append(list, secretView(x))
				}
				return printJSON(list)
			}
			for _, x := range all {
				fmt.Println(keyLine(x))
			}
			return s.printTeamKeys(ctx, args)
		}),
	}
}

// keyLine says what a key is and what it's been used for.
func keyLine(x secret.Secret) string {
	s := x.Name + ": " + describeParams(x)
	if x.LastNote != "" {
		s += " | " + x.LastNote
	}
	if len(x.Projects) > 0 {
		s += " | in " + strings.Join(x.Projects, ", ")
	}
	return s
}

func secretTraceCmd() *cobra.Command {
	return &cobra.Command{
		Use: "trace <name>", Short: "Show what a key was used for", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			all, err := s.Secrets.Trace(ctx, args[0])
			if errors.Is(err, secret.ErrNotFound) && s.project != nil {
				return s.traceTeamKey(ctx, args[0])
			}
			if err != nil {
				return err
			}
			if s.json {
				return printJSON(all)
			}
			for _, u := range all {
				fmt.Println(useLine(u))
			}
			if s.project == nil {
				return nil
			}
			// The team may share one of the same name.
			if err := s.traceTeamKey(ctx, args[0]); !errors.Is(err, secret.ErrNotFound) {
				return err
			}
			return nil
		}),
	}
}

func useLine(u secret.Use) string {
	day := time.UnixMilli(u.At).Format("01-02")
	if u.Agent == secret.Replaced {
		return fmt.Sprintf("%s  replaced; %s files updated", day, u.Note)
	}
	s := fmt.Sprintf("%s  %-7s %s", day, u.Agent, u.Note)
	if u.Project != "" {
		s += ", in " + u.Project
	}
	if len(u.Params) > 0 {
		s += ": " + strings.Join(u.Params, ", ")
	}
	if u.Times > 1 {
		s += fmt.Sprintf(" (%d times)", u.Times)
	}
	if u.Old {
		s += "  [old value]"
	}
	return s
}

func secretScanCmd() *cobra.Command {
	return &cobra.Command{
		Use: "scan", Short: "Look for keys in old conversations, on this computer only", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
			defer stop()
			dirs, err := s.Memories.ClaudeDirs(ctx)
			if err != nil {
				return err
			}
			r, err := s.Secrets.Scan(ctx, chats.List(dirs, home.Codex()), secret.ScanOptions{
				Unnamed:  "Unnamed key",
				Project:  func(dir string) string { return s.Projects.NameOf(ctx, dir) },
				Progress: func(done, all int) { fmt.Fprintf(os.Stderr, "\r%d of %d", done, all) },
			})
			fmt.Fprintln(os.Stderr)
			if errors.Is(err, context.Canceled) {
				fmt.Println("Stopped. Run it again to carry on.")
				return nil
			}
			if err != nil {
				return err
			}
			fmt.Printf("%d new keys in %d conversations\n", r.Found, r.Files)
			if r.Named > 0 {
				fmt.Printf("%d others have a name now\n", r.Named)
			}
			if r.Broken > 0 {
				fmt.Printf("%d couldn't be read\n", r.Broken)
			}
			return nil
		}),
	}
}

func secretCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use: "check [file]...", Short: "Make sure no key is written in these files, or in what's about to be committed",
		RunE: with(func(ctx context.Context, s *session, files []string) error {
			if len(files) == 0 {
				var err error
				if files, err = staged(); err != nil {
					return err
				}
			}
			places, err := s.Secrets.CheckFiles(ctx, files)
			if err != nil {
				return err
			}
			for _, p := range places {
				fmt.Printf("%s:%d has the value of %s\n", p.Path, p.Line, p.Param)
			}
			if len(places) > 0 {
				return errors.New("use the parameter's name instead")
			}
			return nil
		}),
	}
}

// staged lists the files git is about to commit.
func staged() ([]string, error) {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, errors.New("not in a git repository; say which files to check")
	}
	out, err := exec.Command("git", "diff", "--cached", "--name-only", "-z", "--diff-filter=d").Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, filepath.Join(strings.TrimSpace(string(top)), f))
		}
	}
	return files, nil
}

func keyCmd() *cobra.Command {
	c := &cobra.Command{Use: "key", Short: "Back up what unlocks your keys"}
	c.AddCommand(&cobra.Command{
		Use: "export", Short: "Print the recovery code. Keep it somewhere safe", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			code, err := s.Secrets.RecoveryCode(ctx)
			if err != nil {
				return err
			}
			fmt.Println(code)
			return nil
		}),
	}, &cobra.Command{
		Use: "import", Short: "Unlock your keys with a recovery code", Args: cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *session, _ []string) error {
			code, err := readSecret("Recovery code: ")
			if err != nil {
				return err
			}
			if err := s.Secrets.Restore(ctx, string(code)); err != nil {
				return err
			}
			fmt.Println("Your keys are unlocked.")
			return nil
		}),
	})
	return c
}
