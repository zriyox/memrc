package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zriyox/memrc/internal/confedit"
)

// Change is one thing a plan would do, for people to look at first.
type Change struct {
	File   string
	Kind   string // hook, hooks, json, toml, file, note, or memories
	Key    string
	Before string
	After  string
}

// Plan is what turning an agent on or off would change.
type Plan struct {
	Token   string // hand this to Apply
	Changes []Change
	files   []file
}

// file is one file's part of a plan. A nil content means it should not exist.
type file struct {
	path            string
	before, content []byte
	print           string // fingerprint of before
	changes         []change
}

func (f file) same() bool {
	return string(f.before) == string(f.content) && (f.before == nil) == (f.content == nil)
}

func (f file) afterPrint() string {
	if f.content == nil {
		return confedit.Missing
	}
	return confedit.Fingerprint(f.content)
}

// Plan works out what turning an agent on or off would change. It changes
// nothing itself.
func (s *Service) Plan(ctx context.Context, id string, on bool) (Plan, error) {
	a, err := s.find(id)
	if err != nil {
		return Plan{}, err
	}
	var p Plan
	if on {
		p.files, err = s.planOn(ctx, a)
	} else {
		p.files, err = s.planOff(ctx, id)
	}
	if err != nil {
		return Plan{}, err
	}
	for _, f := range p.files {
		for _, c := range f.changes {
			p.Changes = append(p.Changes, c.show(on))
		}
	}
	if !on && id == "claude" {
		fresh, err := s.memories.Unshared(ctx)
		if err != nil {
			return Plan{}, err
		}
		if len(fresh) > 0 {
			p.Changes = append(p.Changes, Change{Kind: "memories", After: strconv.Itoa(len(fresh))})
		}
	}
	p.Token = token(id, on, p.files)
	return p, nil
}

// token pins down what every file looked like, so Apply can tell whether the
// plan someone agreed to is still what would happen.
func token(id string, on bool, files []file) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintln(h, f.path, f.print, f.afterPrint())
	}
	way := "off"
	if on {
		way = "on"
	}
	return id + ":" + way + ":" + hex.EncodeToString(h.Sum(nil))
}

func (s *Service) planOn(ctx context.Context, a Agent) ([]file, error) {
	if _, err := os.Stat(s.Program()); err != nil {
		return nil, ErrNotSetUp
	}
	dirs, err := a.Dirs(ctx)
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("%s: %w", a.Name(), ErrMissing)
	}
	var files []file
	byPath := map[string]int{}
	for _, dir := range dirs {
		for _, e := range a.edits(dir, s.Program()) {
			// People link these to each other, and one note is enough.
			if real, err := filepath.EvalSymlinks(e.file); err == nil && e.kind == kindNote {
				e.file = real
			}
			i, ok := byPath[e.file]
			if !ok {
				content, print, err := confedit.Read(e.file)
				if err != nil {
					return nil, err
				}
				i = len(files)
				byPath[e.file] = i
				files = append(files, file{path: e.file, before: content, content: content, print: print})
			}
			out, before, err := e.apply(files[i].content)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", e.file, err)
			}
			if string(out) != string(files[i].content) || files[i].content == nil {
				files[i].changes = append(files[i].changes, change{e.file, e.kind, e.key, before, e.after()})
			}
			files[i].content = out
		}
	}
	return changed(files), nil
}

// planOff puts files back. One nobody touched since gets its old content, byte
// for byte; in any other, only our own changes are taken out.
func (s *Service) planOff(ctx context.Context, id string) ([]file, error) {
	recs, err := records(ctx, s.db.Read(), id)
	if err != nil {
		return nil, err
	}
	var files []file
	for _, r := range recs {
		content, print, err := confedit.Read(r.path)
		if err != nil {
			return nil, err
		}
		f := file{path: r.path, before: content, content: content, print: print}
		switch {
		case print == r.before:
		case print == r.after && r.backup == "":
			f.content = nil
		case print == r.after:
			if f.content, err = os.ReadFile(r.backup); err != nil {
				return nil, fmt.Errorf("read backup: %w", err)
			}
		default:
			for i := len(r.changes) - 1; i >= 0; i-- {
				if f.content, err = r.changes[i].undo(f.content, id == "codex"); err != nil {
					return nil, fmt.Errorf("%s: %w", r.path, err)
				}
			}
		}
		if !f.same() {
			f.changes = r.changes
		}
		files = append(files, f)
	}
	return changed(files), nil
}

func changed(files []file) []file {
	var out []file
	for _, f := range files {
		if !f.same() {
			out = append(out, f)
		}
	}
	return out
}

// Apply carries out a plan, if it's still the plan that was shown.
func (s *Service) Apply(ctx context.Context, planToken string) error {
	id, rest, _ := strings.Cut(planToken, ":")
	way, _, _ := strings.Cut(rest, ":")
	if way != "on" && way != "off" {
		return ErrChanged
	}
	p, err := s.Plan(ctx, id, way == "on")
	if err != nil {
		return err
	}
	if p.Token != planToken {
		return ErrChanged
	}
	if way == "off" {
		return s.turnOff(ctx, id, p.files)
	}
	return s.turnOn(ctx, id, p.files)
}

func (s *Service) turnOn(ctx context.Context, id string, files []file) error {
	// A takeover that was cut short, or one whose files got replaced, starts over.
	old, err := records(ctx, s.db.Read(), id)
	if err != nil {
		return err
	}
	if len(old) > 0 && len(files) > 0 {
		back, err := s.planOff(ctx, id)
		if err != nil {
			return err
		}
		if err := s.restore(ctx, id, back); err != nil {
			return err
		}
		again, err := s.Plan(ctx, id, true)
		if err != nil {
			return err
		}
		files = again.files
	}
	if len(files) == 0 {
		// It's all there already. Don't ask again for hooks that were approved.
		if now, err := state(ctx, s.db.Read(), id); err != nil || now == On || now == Waiting {
			return err
		}
		return setState(ctx, s.db, id, started(id))
	}
	backups, err := s.backUp(id, files)
	if err != nil {
		return err
	}
	if err := remember(ctx, s.db, id, files, backups); err != nil {
		return err
	}
	for _, f := range files {
		if err := f.write(); err != nil {
			back, planErr := s.planOff(ctx, id)
			if planErr != nil {
				return errors.Join(err, planErr)
			}
			return errors.Join(err, s.restore(ctx, id, back))
		}
	}
	return setState(ctx, s.db, id, started(id))
}

// started is the state right after taking over. Codex wants the user to approve
// new hooks before it runs them.
func started(id string) string {
	if id == "codex" {
		return Waiting
	}
	return On
}

func (s *Service) turnOff(ctx context.Context, id string, files []file) error {
	if id == "claude" {
		if _, err := s.memories.WriteBack(ctx); err != nil {
			return err
		}
	}
	return s.restore(ctx, id, files)
}

func (s *Service) restore(ctx context.Context, id string, files []file) error {
	for _, f := range files {
		if err := f.write(); err != nil {
			return err
		}
	}
	return forget(ctx, s.db, id)
}

func (f file) write() error {
	if f.content != nil {
		return confedit.Write(f.path, f.content, f.print)
	}
	if err := confedit.Delete(f.path, f.print); err != nil {
		return err
	}
	os.Remove(filepath.Dir(f.path)) // only works if that left it empty
	return nil
}

// backUp copies the files a plan is about to change, and says where each went.
func (s *Service) backUp(id string, files []file) (map[string]string, error) {
	dir := filepath.Join(s.home, "backup", "settings", time.Now().Format("2006-01-02-150405.000")+"-"+id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for i, f := range files {
		if f.before == nil {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("%d-%s", i, filepath.Base(f.path)))
		if err := os.WriteFile(path, f.before, 0o600); err != nil {
			return nil, err
		}
		out[f.path] = path
	}
	return out, nil
}

func (c change) show(on bool) Change {
	before := ""
	if c.before != nil {
		before = *c.before
	}
	if on {
		return Change{c.file, c.kind, c.key, before, c.after}
	}
	return Change{c.file, c.kind, c.key, c.after, before}
}
