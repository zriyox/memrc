package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/teamapi"
)

// meta reads a setting, nil if there's none.
func meta(ctx context.Context, q db.Q, key string) ([]byte, error) {
	var v []byte
	err := q.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return v, db.Explain(err)
}

func setMeta(ctx context.Context, tx *sql.Tx, key string, value []byte) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func addMember(ctx context.Context, tx *sql.Tx, m *teamapi.Member, token []byte) error {
	var others int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM member`).Scan(&others); err != nil {
		return err
	}
	m.Admin = others == 0
	_, err := tx.ExecContext(ctx, `INSERT INTO member (id, name, note, token, admin, joined_at, seen_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Name, m.Note, token, m.Admin, m.Seen, m.Seen)
	return err
}

func (s *Server) memberByToken(ctx context.Context, token []byte) (member, error) {
	var m member
	var seen int64
	err := s.db.Read().QueryRowContext(ctx, `SELECT id, admin, locked, seen_at FROM member WHERE token = ? AND removed = 0`, token).Scan(&m.id, &m.admin, &m.locked, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return m, errToken
	}
	if err == nil && now()-seen > seenEvery {
		// Nobody is turned away because this doesn't work.
		_ = s.tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE member SET seen_at = ? WHERE id = ?`, now(), m.id)
			return err
		})
	}
	return m, db.Explain(err)
}

func allMembers(ctx context.Context, q db.Q) ([]teamapi.Member, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, note, admin, seen_at FROM member WHERE removed = 0 ORDER BY joined_at, id`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	out := []teamapi.Member{}
	for rows.Next() {
		var m teamapi.Member
		if err := rows.Scan(&m.ID, &m.Name, &m.Note, &m.Admin, &m.Seen); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, db.Explain(rows.Err())
}

func setNote(ctx context.Context, tx *sql.Tx, id, note string) error {
	return one(tx.ExecContext(ctx, `UPDATE member SET note = ? WHERE id = ? AND removed = 0`, note, id))
}

func lockAll(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE member SET locked = 1`)
	return err
}

func unlockOne(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `UPDATE member SET locked = 0 WHERE id = ?`, id)
	return err
}

// one insists that a statement changed exactly one row.
func one(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n != 1 {
		return errors.Join(errNotFound, err)
	}
	return nil
}

func setAdmin(ctx context.Context, tx *sql.Tx, from, to string) error {
	if err := one(tx.ExecContext(ctx, `UPDATE member SET admin = 0 WHERE id = ? AND admin = 1`, from)); err != nil {
		return err
	}
	return one(tx.ExecContext(ctx, `UPDATE member SET admin = 1 WHERE id = ? AND removed = 0`, to))
}

func setRemoved(ctx context.Context, tx *sql.Tx, id string) error {
	return one(tx.ExecContext(ctx, `UPDATE member SET removed = 1 WHERE id = ? AND removed = 0 AND admin = 0`, id))
}

// repoProof is the hash of what it takes to see a repository, nil if the team
// doesn't share it.
func (s *Server) repoProof(ctx context.Context, id string) ([]byte, error) {
	return repoProof(ctx, s.db.Read(), id)
}

func repoProof(ctx context.Context, q db.Q, id string) ([]byte, error) {
	var proof []byte
	err := q.QueryRowContext(ctx, `SELECT proof FROM repo WHERE id = ? AND bound = 1`, id).Scan(&proof)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return proof, db.Explain(err)
}

// addRepo shares a repository. One that was shared before comes back with
// everything in it, for whoever has the same code.
func addRepo(ctx context.Context, tx *sql.Tx, r teamapi.Repo, proof []byte, m member) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO repo (id, proof, name, bound_by, at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET bound = 1 WHERE proof = excluded.proof`, r.ID, proof, r.Name, m.id, now())
	if err != nil {
		return err
	}
	var kept []byte
	if err := tx.QueryRowContext(ctx, `SELECT proof FROM repo WHERE id = ?`, r.ID).Scan(&kept); err != nil {
		return err
	}
	if string(kept) != string(proof) {
		return errNotFound
	}
	return nil
}

func dropRepo(ctx context.Context, tx *sql.Tx, id string) error {
	return one(tx.ExecContext(ctx, `UPDATE repo SET bound = 0 WHERE id = ? AND bound = 1`, id))
}

func allRepos(ctx context.Context, q db.Q) ([]teamapi.Repo, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name FROM repo WHERE bound = 1 ORDER BY name, id`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	out := []teamapi.Repo{}
	for rows.Next() {
		var r teamapi.Repo
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, db.Explain(rows.Err())
}

func addOrg(ctx context.Context, tx *sql.Tx, name, by string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO org (name, bound_by, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, name, by, now())
	return err
}

func dropOrg(ctx context.Context, tx *sql.Tx, name string) error {
	return one(tx.ExecContext(ctx, `DELETE FROM org WHERE name = ?`, name))
}

func allOrgs(ctx context.Context, q db.Q) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name FROM org ORDER BY name`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, db.Explain(rows.Err())
}

const itemColumns = `id, repo, kind, rev, seq, author, at, gone, data`

func scanItem(row interface{ Scan(...any) error }) (teamapi.Item, error) {
	var it teamapi.Item
	var data string
	err := row.Scan(&it.ID, &it.Repo, &it.Kind, &it.Rev, &it.Seq, &it.Author, &it.At, &it.Gone, &data)
	it.Data = json.RawMessage(data)
	return it, err
}

// save stores an item if nobody changed it since the sender last looked.
func save(ctx context.Context, tx *sql.Tx, it teamapi.Item) (teamapi.Item, error) {
	have, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM item WHERE id = ?`, it.ID))
	isNew := errors.Is(err, sql.ErrNoRows)
	switch {
	case err != nil && !isNew:
		return it, err
	case isNew && it.Rev != 0:
		return it, errNotFound
	case !isNew && (have.Repo != it.Repo || have.Kind != it.Kind):
		return it, errNotFound // not even a hint that it's somewhere else
	case !isNew && have.Rev == it.Rev+1 && have.Author == it.Author && have.Gone == it.Gone && string(have.Data) == string(it.Data):
		return have, nil // they sent it twice because our answer got lost
	case !isNew && have.Rev != it.Rev:
		f := failure{status: 409, code: "changed", item: &have}
		return it, f
	}
	if err := tx.QueryRowContext(ctx, `SELECT ifnull(max(seq), 0) + 1 FROM item WHERE repo = ?`, it.Repo).Scan(&it.Seq); err != nil {
		return it, err
	}
	it.Rev, it.At = it.Rev+1, now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO item (`+itemColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET rev = excluded.rev, seq = excluded.seq, author = excluded.author, at = excluded.at, gone = excluded.gone, data = excluded.data`,
		it.ID, it.Repo, it.Kind, it.Rev, it.Seq, it.Author, it.At, it.Gone, string(it.Data)); err != nil {
		return it, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO history (item_id, rev, author, at, gone, data) VALUES (?, ?, ?, ?, ?, ?)`, it.ID, it.Rev, it.Author, it.At, it.Gone, string(it.Data))
	return it, err
}

// after lists what changed in a repository since someone last asked.
func after(ctx context.Context, q db.Q, repo string, seq int64, limit int) ([]teamapi.Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+itemColumns+` FROM item WHERE repo = ? AND seq > ? ORDER BY seq LIMIT ?`, repo, seq, limit)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var out []teamapi.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, db.Explain(rows.Err())
}
