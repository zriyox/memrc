package team

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/zriyox/memrc/internal/db"
)

const teamColumns = `SELECT id, url, cert, key, token, member_id, seq, down_till FROM team `

func scanTeam(row interface{ Scan(...any) error }) (t Team, err error) {
	err = row.Scan(&t.ID, &t.URL, &t.Cert, &t.key, &t.token, &t.MemberID, &t.Seq, &t.DownTill)
	return t, err
}

// list reads every row of a query.
func list[T any](ctx context.Context, q db.Q, scan func(interface{ Scan(...any) error }) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		x, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, db.Explain(rows.Err())
}

func teams(ctx context.Context, q db.Q) ([]Team, error) {
	return list(ctx, q, scanTeam, teamColumns+`ORDER BY joined_at, id`)
}

func teamByID(ctx context.Context, q db.Q, id string) (Team, error) {
	t, err := scanTeam(q.QueryRowContext(ctx, teamColumns+`WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoTeam
	}
	return t, db.Explain(err)
}

func addTeam(ctx context.Context, tx *sql.Tx, t Team) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO team (id, url, cert, key, token, member_id, joined_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.URL, t.Cert, t.key, t.token, t.MemberID, time.Now().UnixMilli())
	if db.IsDuplicate(err) {
		return ErrAlready
	}
	return err
}

func moveTeam(ctx context.Context, tx *sql.Tx, t Team) error {
	_, err := tx.ExecContext(ctx, `UPDATE team SET url = ?, cert = ?, down_till = 0 WHERE id = ?`, t.URL, t.Cert, t.ID)
	return err
}

func setDown(ctx context.Context, tx *sql.Tx, id string, till int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE team SET down_till = ? WHERE id = ? AND down_till <> ?`, till, id, till)
	return err
}

// dropTeam forgets a team. Its members and repositories go with it.
func dropTeam(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM team WHERE id = ?`, id)
	return err
}

func setMembers(ctx context.Context, tx *sql.Tx, team string, all []Member) error {
	for _, m := range all { // those who left stay: what they wrote still has their name
		if _, err := tx.ExecContext(ctx, `INSERT INTO team_member (team_id, id, name, note, admin) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET name = excluded.name, note = excluded.note, admin = excluded.admin`, team, m.ID, m.Name, m.Note, m.Admin); err != nil {
			return err
		}
	}
	return nil
}

// names says what to call everyone in a team.
func names(ctx context.Context, q db.Q, team string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, CASE note WHEN '' THEN name ELSE note END FROM team_member WHERE team_id = ?`, team)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

const repoColumns = `SELECT project_id, team_id, repo, proof, name, seq FROM team_repo `

func scanRepo(row interface{ Scan(...any) error }) (r Repo, err error) {
	err = row.Scan(&r.ProjectID, &r.TeamID, &r.ID, &r.Proof, &r.Name, &r.Seq)
	return r, err
}

func repos(ctx context.Context, q db.Q) ([]Repo, error) {
	return list(ctx, q, scanRepo, repoColumns+`ORDER BY name, project_id`)
}

func repoOf(ctx context.Context, q db.Q, projectID string) (Repo, error) {
	r, err := scanRepo(q.QueryRowContext(ctx, repoColumns+`WHERE project_id = ?`, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNone
	}
	return r, db.Explain(err)
}

func addRepo(ctx context.Context, tx *sql.Tx, r Repo) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO team_repo (project_id, team_id, repo, proof, name) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		r.ProjectID, r.TeamID, r.ID, r.Proof, r.Name)
	return err
}

// dropRepo forgets a repository, and what else was shared in it. The server has
// it all.
func dropRepo(ctx context.Context, tx *sql.Tx, r Repo) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_item WHERE team_id = ? AND repo = ? AND pending = 0`, r.TeamID, r.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM team_repo WHERE project_id = ?`, r.ProjectID)
	return err
}

// placesOf lists every folder a project has been seen in.
func placesOf(ctx context.Context, q db.Q, projectID string) ([]string, error) {
	return list(ctx, q, func(row interface{ Scan(...any) error }) (s string, err error) {
		err = row.Scan(&s)
		return strings.TrimPrefix(s, "path:"), err
	}, `SELECT alias FROM project_alias WHERE project_id = ? AND alias LIKE 'path:%'`, projectID)
}

// shared is a memory that's shared.
type shared struct {
	itemID, memoryID, teamID string
	repo                     string
	rev                      int64
	author                   string
	sent                     string
	at                       int64 // the memory's UpdatedAt when the two agreed
}

const sharedColumns = `SELECT item_id, memory_id, team_id, repo, rev, author, sent, at FROM team_memory `

func scanShared(row interface{ Scan(...any) error }) (x shared, err error) {
	err = row.Scan(&x.itemID, &x.memoryID, &x.teamID, &x.repo, &x.rev, &x.author, &x.sent, &x.at)
	return x, err
}

func sharedIn(ctx context.Context, q db.Q, team string, repo *string) ([]shared, error) {
	if repo != nil {
		return list(ctx, q, scanShared, sharedColumns+`WHERE team_id = ? AND repo = ?`, team, *repo)
	}
	return list(ctx, q, scanShared, sharedColumns+`WHERE team_id = ?`, team)
}

// unsent lists what may have changed here since the server last heard.
func unsent(ctx context.Context, q db.Q, team string) ([]shared, error) {
	return list(ctx, q, scanShared, sharedColumns+`WHERE team_id = ? AND (rev = 0 OR at <> (SELECT updated_at FROM memory m WHERE m.id = memory_id)) ORDER BY rowid`, team)
}

// sharedBy finds one by the item or the memory. It returns nil if it isn't
// shared.
func sharedBy(ctx context.Context, q db.Q, column, id string) (*shared, error) {
	x, err := scanShared(q.QueryRowContext(ctx, sharedColumns+`WHERE `+column+` = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &x, db.Explain(err)
}

func saveShared(ctx context.Context, tx *sql.Tx, x shared) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO team_memory (item_id, memory_id, team_id, repo, rev, author, sent, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (item_id) DO UPDATE SET rev = excluded.rev, author = excluded.author, sent = excluded.sent, at = excluded.at`,
		x.itemID, x.memoryID, x.teamID, x.repo, x.rev, x.author, x.sent, x.at)
	return err
}

func dropShared(ctx context.Context, tx *sql.Tx, itemID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM team_memory WHERE item_id = ?`, itemID)
	return err
}

// reached notes how far we got in a repository.
func reached(ctx context.Context, tx *sql.Tx, team, repo string, seq int64) error {
	query, args := `UPDATE team_repo SET seq = max(seq, ?) WHERE team_id = ? AND repo = ?`, []any{seq, team, repo}
	if repo == "" {
		query, args = `UPDATE team SET seq = max(seq, ?) WHERE id = ?`, []any{seq, team}
	}
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func addConflict(ctx context.Context, tx *sql.Tx, memoryID, mine string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO team_conflict (memory_id, mine, at) VALUES (?, ?, ?)
		ON CONFLICT DO UPDATE SET mine = excluded.mine, at = excluded.at`, memoryID, mine, time.Now().UnixMilli())
	return err
}

func dropConflict(ctx context.Context, tx *sql.Tx, memoryID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM team_conflict WHERE memory_id = ?`, memoryID)
	return err
}

func conflicts(ctx context.Context, q db.Q) ([]Conflict, error) {
	return list(ctx, q, func(row interface{ Scan(...any) error }) (c Conflict, err error) {
		var mine string
		if err = row.Scan(&c.MemoryID, &mine); err == nil {
			err = json.Unmarshal([]byte(mine), &c.Mine)
		}
		return c, err
	}, `SELECT memory_id, mine FROM team_conflict ORDER BY at, memory_id`)
}

func markOf(ctx context.Context, q db.Q, memoryID string) (string, error) {
	var s string
	err := q.QueryRowContext(ctx, `SELECT mark FROM memory_mark WHERE memory_id = ?`, memoryID).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return s, db.Explain(err)
}

func setMark(ctx context.Context, tx *sql.Tx, memoryID, mark string) error {
	if mark == "" {
		_, err := tx.ExecContext(ctx, `DELETE FROM memory_mark WHERE memory_id = ?`, memoryID)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO memory_mark (memory_id, mark) VALUES (?, ?) ON CONFLICT DO UPDATE SET mark = excluded.mark`, memoryID, mark)
	return err
}

// newest is the latest change there is.
func newest(ctx context.Context, q db.Q) (id int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT ifnull(max(id), 0) FROM event`).Scan(&id)
	return id, db.Explain(err)
}

// seen is how far a session has been told, -1 if it's new to us.
func seen(ctx context.Context, q db.Q, session string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT event_id FROM team_seen WHERE session = ?`, session).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, nil
	}
	return id, db.Explain(err)
}

func setSeen(ctx context.Context, tx *sql.Tx, session string, id int64) error {
	now := time.Now()
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_seen WHERE at < ?`, now.AddDate(0, -1, 0).UnixMilli()); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO team_seen (session, event_id, at) VALUES (?, ?, ?)
		ON CONFLICT DO UPDATE SET event_id = excluded.event_id, at = excluded.at`, session, id, now.UnixMilli())
	return err
}

// newsFor lists what colleagues changed in a repository after a certain change,
// each memory once.
func newsFor(ctx context.Context, q db.Q, r Repo, after int64) ([]News, error) {
	return list(ctx, q, func(row interface{ Scan(...any) error }) (n News, err error) {
		err = row.Scan(&n.MemoryID, &n.Num, &n.Title, &n.Gone, &n.Who)
		return n, err
	}, `SELECT m.id, m.num, m.title, m.state = 'archived', substr(e.actor, length(?) + 1)
		FROM event e JOIN memory m ON m.id = e.memory_id JOIN team_memory t ON t.memory_id = m.id
		WHERE e.id IN (SELECT max(id) FROM event WHERE id > ? AND actor LIKE ? || '%' GROUP BY memory_id)
		AND t.team_id = ? AND t.repo IN ('', ?) ORDER BY e.id`, Colleague, after, Colleague, r.TeamID, r.ID)
}

// viewFor lists the memories a team shares, with who wrote them.
func viewFor(ctx context.Context, q db.Q) ([]Shared, error) {
	return list(ctx, q, func(row interface{ Scan(...any) error }) (x Shared, err error) {
		err = row.Scan(&x.MemoryID, &x.TeamID, &x.Repo, &x.Who, &x.Author, &x.Mine, &x.Sent, &x.Mark)
		return x, err
	}, `SELECT t.memory_id, t.team_id, t.repo, ifnull(CASE p.note WHEN '' THEN p.name ELSE p.note END, ''), t.author, t.author = g.member_id, t.rev > 0, ifnull(k.mark, '')
		FROM team_memory t JOIN team g ON g.id = t.team_id
		LEFT JOIN team_member p ON p.team_id = t.team_id AND p.id = t.author
		LEFT JOIN memory_mark k ON k.memory_id = t.memory_id`)
}

func identity(ctx context.Context, q db.Q, team string) ([]byte, error) {
	var sealed []byte
	err := q.QueryRowContext(ctx, `SELECT identity FROM team WHERE id = ?`, team).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoTeam
	}
	return sealed, db.Explain(err)
}

func setIdentity(ctx context.Context, tx *sql.Tx, team string, sealed []byte) error {
	_, err := tx.ExecContext(ctx, `UPDATE team SET identity = ? WHERE id = ?`, sealed, team)
	return err
}

func items(ctx context.Context, q db.Q, where string, args ...any) ([]Item, error) {
	return list(ctx, q, func(row interface{ Scan(...any) error }) (x Item, err error) {
		var data string
		err = row.Scan(&x.ID, &x.TeamID, &x.Repo, &x.Kind, &x.Rev, &x.Author, &x.At, &x.Gone, &data)
		x.Data = json.RawMessage(data)
		return x, err
	}, `SELECT id, team_id, repo, kind, rev, author, at, gone, data FROM team_item `+where, args...)
}

// saveItem stores an item, unless we have a newer one.
func saveItem(ctx context.Context, tx *sql.Tx, x Item, pending bool) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO team_item (id, team_id, repo, kind, rev, author, at, gone, data, pending) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET rev = excluded.rev, author = excluded.author, at = excluded.at, gone = excluded.gone, data = excluded.data, pending = excluded.pending
		WHERE excluded.rev >= rev`, x.ID, x.TeamID, x.Repo, x.Kind, x.Rev, x.Author, x.At, x.Gone, string(x.Data), pending)
	return err
}
