package agent

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/zriyox/memrc/internal/confedit"
	"github.com/zriyox/memrc/skills"
)

// Refresh gives agents the skill and the note that come with this memrc, if
// they still have those of an older one. Whatever the user changed in them
// stays, and so do hooks: Codex would ask for its approval again.
func (s *Service) Refresh(ctx context.Context) error {
	var problems []error
	for _, a := range s.agents {
		if st, err := state(ctx, s.db.Read(), a.ID()); err != nil || st == Off {
			problems = append(problems, err)
			continue
		}
		recs, err := records(ctx, s.db.Read(), a.ID())
		problems = append(problems, err)
		for _, r := range recs {
			for _, c := range r.changes {
				problems = append(problems, s.refresh(ctx, a.ID(), r, c))
			}
		}
		problems = append(problems, s.addHooks(ctx, a))
	}
	return errors.Join(problems...)
}

// newHooks are hooks a later memrc added for an agent that asks nobody to
// approve them. Codex isn't among them: it would ask again.
var newHooks = map[string][]string{"gemini": {"PreCompress"}}

// addHooks gives an agent that was taken over the hooks it doesn't have yet,
// and nothing else: whatever the user changed since stays as they left it. A
// file that can't be read is left for them to sort out.
func (s *Service) addHooks(ctx context.Context, a Agent) error {
	if len(newHooks[a.ID()]) == 0 {
		return nil
	}
	if st, err := state(ctx, s.db.Read(), a.ID()); err != nil || st == Off {
		return err
	}
	recs, err := records(ctx, s.db.Read(), a.ID())
	if err != nil || len(recs) == 0 {
		return err
	}
	dirs, err := a.Dirs(ctx)
	if err != nil {
		return nil
	}
	var problems []error
	ours := map[string]bool{} // files we changed when taking over; others aren't ours to touch
	for _, r := range recs {
		ours[r.path] = true
	}
	for _, dir := range dirs {
		for _, e := range a.edits(dir, s.Program()) {
			if e.kind == kindHook && ours[e.file] && slices.Contains(newHooks[a.ID()], e.key) {
				problems = append(problems, s.addHook(ctx, a.ID(), e))
			}
		}
	}
	return errors.Join(problems...)
}

func (s *Service) addHook(ctx context.Context, agent string, e edit) error {
	now, print, err := confedit.Read(e.file)
	if err != nil || now == nil {
		return nil
	}
	out, before, err := e.apply(now)
	if err != nil || string(out) == string(now) {
		return nil
	}
	if err := confedit.Write(e.file, out, print); err != nil {
		return err
	}
	c := change{e.file, e.kind, e.key, before, e.after()}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		return added(ctx, tx, agent, c, confedit.Fingerprint(now), confedit.Fingerprint(out))
	})
}

func (s *Service) refresh(ctx context.Context, agent string, r record, c change) error {
	want := ""
	switch c.kind {
	case kindFile:
		want = skills.Memrc
	case kindNote:
		want = skills.Note
	}
	if want == "" || want == c.after {
		return nil
	}
	now, print, err := confedit.Read(r.path)
	if err != nil || now == nil {
		return err
	}
	old, fresh := []byte(c.after), []byte(want)
	if c.kind == kindNote {
		old, fresh = confedit.PutNote(now, c.after), confedit.PutNote(now, want)
	}
	switch string(now) {
	case string(fresh): // we were interrupted before we could write it down
	case string(old):
		if err := confedit.Write(r.path, fresh, print); err != nil {
			return err
		}
	default:
		return nil // the user has other ideas
	}
	c.after = want
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		return renew(ctx, tx, agent, c, confedit.Fingerprint(old), confedit.Fingerprint(fresh))
	})
}
