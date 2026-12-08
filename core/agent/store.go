package agent

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zriyox/memrc/internal/db"
)

// change is one recorded edit. before is nil when there was nothing.
type change struct {
	file, kind, key string
	before          *string
	after           string
}

// record is one file we changed.
type record struct {
	path, backup, before, after string
	changes                     []change
}

func records(ctx context.Context, q db.Q, agent string) ([]record, error) {
	rows, err := q.QueryContext(ctx, `SELECT path, ifnull(backup, ''), before, after FROM takeover_file WHERE agent = ? ORDER BY path`, agent)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []record
	at := map[string]int{}
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.path, &r.backup, &r.before, &r.after); err != nil {
			return nil, err
		}
		at[r.path] = len(all)
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, db.Explain(err)
	}
	rows.Close()
	changes, err := q.QueryContext(ctx, `SELECT file, kind, key, before, after FROM takeover_change WHERE agent = ? ORDER BY id`, agent)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer changes.Close()
	for changes.Next() {
		var c change
		var before sql.NullString
		if err := changes.Scan(&c.file, &c.kind, &c.key, &before, &c.after); err != nil {
			return nil, err
		}
		if before.Valid {
			c.before = &before.String
		}
		all[at[c.file]].changes = append(all[at[c.file]].changes, c)
	}
	return all, changes.Err()
}

// remember writes down what is about to change. It has to come first, so a
// crash halfway can be cleaned up.
func remember(ctx context.Context, d *db.DB, agent string, files []file, backups map[string]string) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		if err := ensure(ctx, tx, agent); err != nil {
			return err
		}
		for _, f := range files {
			backup := sql.NullString{String: backups[f.path], Valid: backups[f.path] != ""}
			if _, err := tx.ExecContext(ctx, `INSERT INTO takeover_file (agent, path, backup, before, after) VALUES (?, ?, ?, ?, ?)`,
				agent, f.path, backup, f.print, f.afterPrint()); err != nil {
				return err
			}
			for _, c := range f.changes {
				if _, err := tx.ExecContext(ctx, `INSERT INTO takeover_change (agent, file, kind, key, before, after, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
					agent, c.file, c.kind, c.key, c.before, c.after, time.Now().UnixMilli()); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// forget means the agent's settings are its own again.
func forget(ctx context.Context, d *db.DB, agent string) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		for _, step := range []string{
			`DELETE FROM takeover_change WHERE agent = ?`,
			`DELETE FROM takeover_file WHERE agent = ?`,
			`UPDATE agent SET state = 'off' WHERE id = ?`,
		} {
			if _, err := tx.ExecContext(ctx, step, agent); err != nil {
				return err
			}
		}
		return nil
	})
}

func state(ctx context.Context, q db.Q, agent string) (string, error) {
	var st string
	err := q.QueryRowContext(ctx, `SELECT state FROM agent WHERE id = ?`, agent).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return Off, nil
	}
	return st, db.Explain(err)
}

func setState(ctx context.Context, d *db.DB, agent, st string) error {
	return d.Tx(ctx, func(tx *sql.Tx) error {
		if err := ensure(ctx, tx, agent); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE agent SET state = ? WHERE id = ?`, st, agent)
		return err
	})
}

func ensure(ctx context.Context, tx *sql.Tx, agent string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO agent (id) VALUES (?) ON CONFLICT (id) DO NOTHING`, agent)
	return err
}

// renew notes that something of ours was replaced with a newer one. A file that
// had nothing but our changes in it still doesn't.
func renew(ctx context.Context, tx *sql.Tx, agent string, c change, old, fresh string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE takeover_change SET after = ? WHERE agent = ? AND file = ? AND kind = ? AND key = ?`,
		c.after, agent, c.file, c.kind, c.key); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE takeover_file SET after = ? WHERE agent = ? AND path = ? AND after = ?`, fresh, agent, c.file, old)
	return err
}

// added records a change made after the takeover, so that it's taken out again
// with the rest. The file counts as untouched if it was before.
func added(ctx context.Context, tx *sql.Tx, agent string, c change, old, fresh string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO takeover_change (agent, file, kind, key, before, after, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		agent, c.file, c.kind, c.key, c.before, c.after, time.Now().UnixMilli()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE takeover_file SET after = ? WHERE agent = ? AND path = ? AND after = ?`, fresh, agent, c.file, old)
	return err
}
