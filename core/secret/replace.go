package secret

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/internal/confedit"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/vault"
)

// Replacement is a new value for a parameter.
type Replacement struct {
	Ref, Param string
	Value      []byte
	Guess      int64    // take the value from a k-number instead
	Files      []string // files to update, out of what FindOld found
	Together   bool     // also for the other keys with the same value
	Alone      bool     // only for this one
}

// Report says what replacing a key did to files.
type Report struct {
	Changed []string
	Skipped []Skipped
}

// Skipped is a file that was left alone, and why.
type Skipped struct{ Path, Why string }

// Replace gives a parameter a new value, and puts it in files that had the old
// one. The old value can be brought back for a week.
func (s *Service) Replace(ctx context.Context, r Replacement, actor string) (Report, error) {
	v, err := s.vault(ctx)
	if err != nil {
		return Report{}, err
	}
	var old, value []byte
	var id string
	var rev int64
	defer func() { wipe([][]byte{old, value}) }()
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if id, err = idOf(ctx, tx, r.Ref); err != nil {
			return err
		}
		if value = r.Value; r.Guess != 0 {
			if value, err = guessValue(ctx, tx, v, r.Guess); err != nil {
				return err
			}
		}
		if len(value) == 0 {
			return errors.New("the new value is empty")
		}
		p, err := param(ctx, tx, id, r.Param)
		if err != nil {
			return err
		}
		if !p.secret() {
			return fmt.Errorf("%s isn't secret, so just save it again", r.Param)
		}
		others, err := sharers(ctx, tx, p)
		if err != nil {
			return err
		}
		if len(others) > 0 && !r.Together && !r.Alone {
			return ErrShared
		}
		sw := swapping{id: id, param: r.Param, value: value, files: r.Files, together: r.Together}
		if rev, err = s.swap(ctx, tx, v, sw); err != nil {
			return err
		}
		dropGuess(ctx, tx, v.Fingerprint(value))
		old, err = oldValue(ctx, tx, v, id, r.Param, rev)
		return err
	})
	if err != nil {
		return Report{}, err
	}
	rep := rewrite(r.Files, old, value)
	return rep, s.replaced(ctx, id, r.Param, rev, actor, rep)
}

// swapping is a change of value.
type swapping struct {
	id, param string
	value     []byte
	files     []string
	together  bool
}

// swap changes a value in the database and keeps the old one for a week. It
// returns the revision the old value belonged to.
func (s *Service) swap(ctx context.Context, tx *sql.Tx, v *vault.Vault, sw swapping) (int64, error) {
	p, err := param(ctx, tx, sw.id, sw.param)
	if err != nil {
		return 0, err
	}
	if sw.together && p.sameSecret != "" {
		// Change it where it's kept, and everyone who shares it follows.
		if p, err = param(ctx, tx, p.sameSecret, p.sameName); err != nil {
			return 0, err
		}
	}
	home := p
	if p.sameSecret != "" {
		if home, err = param(ctx, tx, p.sameSecret, p.sameName); err != nil {
			return 0, err
		}
	}
	old, err := v.Open(home.cipher, bind(home.secretID, home.name))
	if err != nil {
		return 0, err
	}
	defer wipe([][]byte{old})
	print := v.Fingerprint(sw.value)
	if bytes.Equal(print, home.fingerprint) {
		return 0, errors.New("that's the value it already has")
	}
	rev, err := keepOld(ctx, tx, sw, v.Seal(old, bind(sw.id, sw.param)), home.fingerprint)
	if err != nil {
		return 0, err
	}
	if !sw.together {
		if err := s.handOver(ctx, tx, v, p); err != nil {
			return 0, err
		}
	}
	owner, err := ownerOf(ctx, tx, print)
	if err != nil {
		return 0, err
	}
	if owner.name == "" {
		return rev, saveCipher(ctx, tx, p.secretID, p.name, v.Seal(sw.value, bind(p.secretID, p.name)), print)
	}
	// Someone else already has the new value. Whoever pointed here follows along.
	followers, err := pointersTo(ctx, tx, p.secretID, p.name)
	if err != nil {
		return 0, err
	}
	for _, f := range append(followers, p) {
		if err := savePointer(ctx, tx, f.secretID, f.name, owner); err != nil {
			return 0, err
		}
	}
	return rev, nil
}

// keepOld files the old value away, along with the files it may be in.
func keepOld(ctx context.Context, tx *sql.Tx, sw swapping, cipher, fingerprint []byte) (rev int64, err error) {
	if err := expire(ctx, tx); err != nil {
		return 0, err
	}
	now := time.Now()
	if err := tx.QueryRowContext(ctx, `UPDATE secret SET rev = rev + 1, updated_at = ? WHERE id = ? RETURNING rev - 1`,
		now.UnixMilli(), sw.id).Scan(&rev); err != nil {
		return 0, err
	}
	// Only one step back is kept.
	for _, table := range []string{"secret_old", "secret_file"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE secret_id = ? AND name = ?`, sw.id, sw.param); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO secret_old (secret_id, name, rev, cipher, fingerprint, gone_at) VALUES (?, ?, ?, ?, ?, ?)`,
		sw.id, sw.param, rev, cipher, fingerprint, now.Add(oldKept).UnixMilli()); err != nil {
		return 0, err
	}
	for _, path := range sw.files {
		if _, err := tx.ExecContext(ctx, `INSERT INTO secret_file (secret_id, name, rev, path) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			sw.id, sw.param, rev, path); err != nil {
			return 0, err
		}
	}
	return rev, nil
}

// replaced writes down how it went. Files that weren't changed are forgotten,
// so going back won't touch them either.
func (s *Service) replaced(ctx context.Context, id, param string, rev int64, actor string, rep Report) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		for _, f := range rep.Skipped {
			if _, err := tx.ExecContext(ctx, `DELETE FROM secret_file WHERE secret_id = ? AND name = ? AND rev = ? AND path = ?`,
				id, param, rev, f.Path); err != nil {
				return err
			}
		}
		return noteReplaced(ctx, tx, id, actor, len(rep.Changed))
	})
}

// noteReplaced puts a replacement in the key's history and in everyone's.
func noteReplaced(ctx context.Context, tx *sql.Tx, id, actor string, files int) error {
	if err := recordUse(ctx, tx, id, By{Agent: Replaced, Note: strconv.Itoa(files)}, nil, time.Now().UnixMilli()); err != nil {
		return err
	}
	var name string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM secret WHERE id = ?`, id).Scan(&name); err != nil {
		return err
	}
	_, err := event.Record(ctx, tx, event.Event{Kind: "key_replace", Actor: actor, Note: name})
	return err
}

// Revert brings back a parameter's previous value, in the database and in the
// files that were changed along with it.
func (s *Service) Revert(ctx context.Context, ref, name, actor string) (Report, error) {
	v, err := s.vault(ctx)
	if err != nil {
		return Report{}, err
	}
	q := s.db.Read()
	id, err := idOf(ctx, q, ref)
	if err != nil {
		return Report{}, err
	}
	was, err := lastOld(ctx, q, id, name)
	if err != nil {
		return Report{}, err
	}
	if was.cipher == nil {
		return Report{}, ErrNoOld
	}
	value, err := v.Open(was.cipher, bind(id, name))
	if err != nil {
		return Report{}, err
	}
	files, err := oldFiles(ctx, q, id, name, was.rev)
	if err != nil {
		return Report{}, err
	}
	// Those that shared the value when it was replaced keep sharing it.
	return s.Replace(ctx, Replacement{Ref: id, Param: name, Value: value, Files: files, Together: true}, actor)
}

type oldRow struct {
	rev    int64
	cipher []byte
}

// lastOld is a parameter's previous value. A nil cipher means there's none.
func lastOld(ctx context.Context, q db.Q, id, name string) (o oldRow, err error) {
	err = q.QueryRowContext(ctx, `SELECT rev, cipher FROM secret_old WHERE secret_id = ? AND name = ? AND gone_at > ?
		ORDER BY rev DESC LIMIT 1`, id, name, time.Now().UnixMilli()).Scan(&o.rev, &o.cipher)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return o, err
}

// oldFiles are the files that changed along with a value.
func oldFiles(ctx context.Context, q db.Q, id, name string, rev int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT path FROM secret_file WHERE secret_id = ? AND name = ? AND rev = ? ORDER BY path`, id, name, rev)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func oldValue(ctx context.Context, tx *sql.Tx, v *vault.Vault, id, name string, rev int64) ([]byte, error) {
	var cipher []byte
	if err := tx.QueryRowContext(ctx, `SELECT cipher FROM secret_old WHERE secret_id = ? AND name = ? AND rev = ?`,
		id, name, rev).Scan(&cipher); err != nil {
		return nil, err
	}
	return v.Open(cipher, bind(id, name))
}

// Why a file was skipped.
const (
	WhyGone   = "it doesn't have the old value any more"
	WhyBoth   = "it already has the new value somewhere, so this couldn't be undone"
	WhyFailed = "it couldn't be written"
)

// rewrite puts the new value in place of the old one. No copy of a file is kept:
// it would have the key in it.
func rewrite(paths []string, old, value []byte) (rep Report) {
	for _, path := range paths {
		body, print, err := confedit.Read(path)
		why := ""
		switch {
		case err != nil:
			why = WhyFailed
		case !bytes.Contains(body, old):
			why = WhyGone
		case bytes.Contains(bytes.ReplaceAll(body, old, nil), value):
			why = WhyBoth
		case confedit.Write(path, bytes.ReplaceAll(body, old, value), print) != nil:
			why = WhyFailed
		}
		if why != "" {
			rep.Skipped = append(rep.Skipped, Skipped{path, why})
			continue
		}
		rep.Changed = append(rep.Changed, path)
	}
	return rep
}
