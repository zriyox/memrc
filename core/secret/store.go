package secret

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/db"
)

// row is a stored parameter.
type row struct {
	secretID, name       string
	plain                sql.NullString
	cipher, fingerprint  []byte
	sameSecret, sameName string
}

func (r row) secret() bool { return !r.plain.Valid }

const rowColumns = `SELECT secret_id, name, plain, cipher, fingerprint, ifnull(same_secret, ''), ifnull(same_name, '') FROM secret_param `

func scanRows(ctx context.Context, q db.Q, where string, args ...any) ([]row, error) {
	rows, err := q.QueryContext(ctx, rowColumns+where, args...)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.secretID, &r.name, &r.plain, &r.cipher, &r.fingerprint, &r.sameSecret, &r.sameName); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, rows.Err()
}

func first(all []row, err error) (row, error) {
	if err != nil || len(all) == 0 {
		return row{}, err
	}
	return all[0], nil
}

func params(ctx context.Context, q db.Q, id string) ([]row, error) {
	return scanRows(ctx, q, `WHERE secret_id = ? ORDER BY rowid`, id)
}

func param(ctx context.Context, q db.Q, id, name string) (row, error) {
	r, err := first(scanRows(ctx, q, `WHERE secret_id = ? AND name = ?`, id, name))
	if err == nil && r.name == "" {
		err = ErrNoParam
	}
	return r, err
}

// ownerOf finds the parameter that holds a value. A zero row means none does.
func ownerOf(ctx context.Context, q db.Q, fingerprint []byte) (row, error) {
	return first(scanRows(ctx, q, `WHERE fingerprint = ?`, fingerprint))
}

func pointersTo(ctx context.Context, q db.Q, id, name string) ([]row, error) {
	return scanRows(ctx, q, `WHERE same_secret = ? AND same_name = ? ORDER BY rowid`, id, name)
}

func anyCipher(ctx context.Context, q db.Q) (row, error) {
	return first(scanRows(ctx, q, `WHERE cipher IS NOT NULL LIMIT 1`))
}

func anyLocked(ctx context.Context, q db.Q) (yes bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM secret_param WHERE cipher IS NOT NULL)`).Scan(&yes)
	return yes, db.Explain(err)
}

const upsert = `INSERT INTO secret_param (secret_id, name, plain, cipher, fingerprint, same_secret, same_name) VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (secret_id, name) DO UPDATE SET plain = excluded.plain, cipher = excluded.cipher,
	fingerprint = excluded.fingerprint, same_secret = excluded.same_secret, same_name = excluded.same_name`

func savePlain(ctx context.Context, tx *sql.Tx, id, name, plain string) error {
	_, err := tx.ExecContext(ctx, upsert, id, name, plain, nil, nil, nil, nil)
	return err
}

func saveCipher(ctx context.Context, tx *sql.Tx, id, name string, cipher, fingerprint []byte) error {
	_, err := tx.ExecContext(ctx, upsert, id, name, nil, cipher, fingerprint, nil, nil)
	return err
}

func savePointer(ctx context.Context, tx *sql.Tx, id, name string, to row) error {
	_, err := tx.ExecContext(ctx, upsert, id, name, nil, nil, nil, to.secretID, to.name)
	return err
}

func idOf(ctx context.Context, q db.Q, ref string) (id string, err error) {
	err = q.QueryRowContext(ctx, `SELECT id FROM secret WHERE name = ?1 OR id = ?1`, ref).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, db.Explain(err)
}

// ensure finds a key by name or makes an empty one.
func ensure(ctx context.Context, tx *sql.Tx, name string) (id string, fresh bool, err error) {
	id, err = idOf(ctx, tx, name)
	if !errors.Is(err, ErrNotFound) {
		return id, false, err
	}
	id = uuid.Must(uuid.NewV7()).String()
	now := time.Now().UnixMilli()
	_, err = tx.ExecContext(ctx, `INSERT INTO secret (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`, id, name, now, now)
	return id, true, err
}

func rename(ctx context.Context, tx *sql.Tx, id, name string) error {
	_, err := tx.ExecContext(ctx, `UPDATE secret SET name = ?, updated_at = ? WHERE id = ?`, name, time.Now().UnixMilli(), id)
	if db.IsDuplicate(err) {
		return ErrTaken
	}
	return err
}

func remove(ctx context.Context, tx *sql.Tx, id string) (name string, err error) {
	if err := tx.QueryRowContext(ctx, `SELECT name FROM secret WHERE id = ?`, id).Scan(&name); err != nil {
		return "", err
	}
	// Pointers inside the same key would block the delete.
	for _, step := range []string{
		`DELETE FROM secret_param WHERE secret_id = ? AND same_secret IS NOT NULL`,
		`DELETE FROM secret WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, step, id); err != nil {
			return "", err
		}
	}
	return name, nil
}

func allIDs(ctx context.Context, q db.Q) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.id FROM secret s LEFT JOIN secret_use u ON u.secret_id = s.id
		GROUP BY s.id ORDER BY max(ifnull(u.last_at, s.created_at)) DESC, s.rowid DESC`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// recordUse notes what a key was used for. The same thing again only counts up.
func recordUse(ctx context.Context, tx *sql.Tx, id string, by By, params []string, at int64) error {
	slices.Sort(params)
	_, err := tx.ExecContext(ctx, `INSERT INTO secret_use (secret_id, rev, agent, note, project, params, last_at)
		VALUES (?1, (SELECT rev FROM secret WHERE id = ?1), ?2, ?3, ?4, ?5, ?6)
		ON CONFLICT DO UPDATE SET times = times + 1, last_at = max(last_at, excluded.last_at)`,
		id, by.Agent, by.Note, by.Project, strings.Join(params, " "), at)
	return err
}

func uses(ctx context.Context, q db.Q, id string) ([]Use, error) {
	rows, err := q.QueryContext(ctx, `SELECT u.agent, u.note, u.project, u.params, u.times, u.last_at, u.rev < s.rev
		FROM secret_use u JOIN secret s ON s.id = u.secret_id WHERE s.id = ?
		ORDER BY u.rev DESC, u.agent = ? ASC, u.last_at DESC`, id, Replaced)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []Use
	for rows.Next() {
		var u Use
		var params string
		if err := rows.Scan(&u.Agent, &u.Note, &u.Project, &params, &u.Times, &u.At, &u.Old); err != nil {
			return nil, err
		}
		u.Old = u.Old && u.Agent != Replaced
		u.Params = strings.Fields(params)
		all = append(all, u)
	}
	return all, rows.Err()
}

// get puts a key together from its parts.
func (s *Service) get(ctx context.Context, id string) (Secret, error) {
	q := s.db.Read()
	x := Secret{ID: id}
	if err := q.QueryRowContext(ctx, `SELECT name, rev, created_at FROM secret WHERE id = ?`, id).Scan(&x.Name, &x.Rev, &x.CreatedAt); err != nil {
		return x, db.Explain(err)
	}
	rows, err := params(ctx, q, id)
	if err != nil {
		return x, err
	}
	for _, r := range rows {
		p := Param{Name: r.name, Secret: r.secret(), Plain: r.plain.String}
		if p.Shared, err = sharers(ctx, q, r); err != nil {
			return x, err
		}
		x.Params = append(x.Params, p)
		old, err := lastOld(ctx, q, id, r.name)
		if err != nil {
			return x, err
		}
		if old.cipher != nil {
			x.CanRevert = append(x.CanRevert, r.name)
		}
	}
	history, err := uses(ctx, q, id)
	seen := map[string]bool{}
	for _, u := range history {
		if u.Old || u.Agent == Replaced || u.Agent == "you" {
			continue
		}
		if u.At > x.LastAt {
			x.LastAt, x.LastNote = u.At, u.Note
		}
		if u.Project != "" && !slices.Contains(x.Projects, u.Project) {
			x.Projects = append(x.Projects, u.Project)
		}
		if !seen[u.Agent] {
			seen[u.Agent] = true
			x.Agents = append(x.Agents, u.Agent)
		}
	}
	return x, err
}

// sharers names the other keys with the same value.
func sharers(ctx context.Context, q db.Q, r row) ([]string, error) {
	id, name := r.secretID, r.name
	if r.sameSecret != "" {
		id, name = r.sameSecret, r.sameName
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT s.name FROM secret_param p JOIN secret s ON s.id = p.secret_id
		WHERE ((p.same_secret = ?1 AND p.same_name = ?2) OR (p.secret_id = ?1 AND p.name = ?2)) AND s.id <> ?3 ORDER BY s.name`, id, name, r.secretID)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
