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
	"strings"

	"github.com/spf13/cobra"

	"github.com/zriyox/memrc/core/secret"
)

func secretReplaceCmd() *cobra.Command {
	var from string
	var yes, noFiles, together, alone bool
	c := &cobra.Command{
		Use: "replace <name> <parameter>", Short: "Give a key a new value", Args: cobra.ExactArgs(2),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			r := secret.Replacement{Ref: args[0], Param: args[1], Together: together, Alone: alone}
			var err error
			if from != "" {
				r.Guess, err = guessID(strings.TrimPrefix(from, "@"))
			} else {
				r.Value, err = readSecret("New value: ")
			}
			if err != nil {
				return err
			}
			if !noFiles {
				if r.Files, err = s.pickFiles(ctx, args[0], args[1], yes); err != nil {
					return err
				}
			}
			rep, err := s.Secrets.Replace(ctx, r, s.who())
			if errors.Is(err, secret.ErrShared) {
				return fmt.Errorf("%w. Add --together to change them all, or --alone for just this one", err)
			}
			if err != nil {
				return err
			}
			printReport(rep)
			return nil
		}),
	}
	c.Flags().StringVar(&from, "from", "", "take the value from something memrc noticed, like @k1")
	c.Flags().BoolVar(&yes, "yes", false, "update every file that has the old value")
	c.Flags().BoolVar(&noFiles, "no-files", false, "don't touch any files")
	c.Flags().BoolVar(&together, "together", false, "also change keys with the same value")
	c.Flags().BoolVar(&alone, "alone", false, "only change this one")
	c.MarkFlagsMutuallyExclusive("yes", "no-files")
	c.MarkFlagsMutuallyExclusive("together", "alone")
	return c
}

// pickFiles asks which files with the old value to update.
func (s *session) pickFiles(ctx context.Context, name, param string, yes bool) ([]string, error) {
	places, err := s.Secrets.FindOld(ctx, name, param)
	if err != nil || len(places) == 0 {
		return nil, err
	}
	fmt.Println("These files have the old value:")
	var files []string
	for _, p := range places {
		fmt.Printf("  %s:%d\n", p.Path, p.Line)
		files = append(files, p.Path)
	}
	if yes {
		return files, nil
	}
	fmt.Println("Update them?")
	if !agreed() {
		return nil, errors.New("nothing was changed. Use --yes to update the files, or --no-files to leave them")
	}
	return files, nil
}

func printReport(r secret.Report) {
	fmt.Printf("replaced; %d files updated\n", len(r.Changed))
	for _, f := range r.Skipped {
		fmt.Printf("  left alone: %s (%s)\n", f.Path, f.Why)
	}
}

// readSecret reads a value without showing it.
func readSecret(prompt string) ([]byte, error) {
	if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprint(os.Stderr, prompt)
		quiet := func(arg string) {
			c := exec.Command("stty", arg)
			c.Stdin = os.Stdin
			c.Run()
		}
		quiet("-echo")
		defer func() { quiet("echo"); fmt.Fprintln(os.Stderr) }()
		// Ctrl-C mustn't leave a terminal that doesn't show what you type.
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		defer signal.Stop(stop)
		go func() {
			<-stop
			quiet("echo")
			os.Exit(130)
		}()
		var line []byte
		for b := make([]byte, 1); ; {
			if n, err := os.Stdin.Read(b); n == 0 || err != nil || b[0] == '\n' {
				return line, nil
			}
			line = append(line, b[0])
		}
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
	return bytes.TrimSpace(raw), err
}

func secretRevertCmd() *cobra.Command {
	return &cobra.Command{
		Use: "revert <name> <parameter>", Short: "Bring back a key's previous value", Args: cobra.ExactArgs(2),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			rep, err := s.Secrets.Revert(ctx, args[0], args[1], s.who())
			if err != nil {
				return err
			}
			printReport(rep)
			return nil
		}),
	}
}

func secretRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use: "rename <name> <new name>", Short: "Give a key another name", Args: cobra.ExactArgs(2),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			if err := s.Secrets.Rename(ctx, args[0], args[1]); err != nil {
				return err
			}
			return s.say("renamed to", args[1])
		}),
	}
}

func secretDeleteCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use: "delete <name>", Short: "Delete a key for good", Args: cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *session, args []string) error {
			if !yes {
				fmt.Printf("Delete %s and its history? There's no way back.\n", args[0])
				if !agreed() {
					return errors.New("nothing was deleted")
				}
			}
			if err := s.Secrets.Delete(ctx, args[0], s.who()); err != nil {
				return err
			}
			return s.say("deleted", args[0])
		}),
	}
	c.Flags().BoolVar(&yes, "yes", false, "don't ask")
	return c
}
