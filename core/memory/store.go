package memory

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

const columns = `SELECT id, num, ifnull(project_id, ''), kind, title, summary, body, ifnull(quote, ''), state, pinned,
	ifnull(agent, ''), ifnull(thread_id, ''), uses, ifnull(used_at, 0), created_at, updated_at FROM memory `

func scan(row interface{ Scan(...any) error }) (m Memory, err error) {
	err = row.Scan(&m.ID, &m.Num, &m.ProjectID, &m.Kind, &m.Title, &m.Summary, &m.Body, &m.Quote, &m.State, &m.Pinned,
		&m.Agent, &m.Thread, &m.Uses, &m.UsedAt, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

func one(ctx context.Context, q db.Q, where string, args ...any) (Memory, error) {
	m, err := scan(q.QueryRowContext(ctx, columns+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Memory{}, ErrNotFound
	}
	return m, db.Explain(err)
}

func many(ctx context.Context, q db.Q, where string, args ...any) ([]Memory, error) {
	rows, err := q.QueryContext(ctx, columns+where, args...)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []Memory
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// byRef finds a memory by "m12" or by its full ID.
func byRef(ctx context.Context, q db.Q, ref string) (Memory, error) {
	if digits, ok := strings.CutPrefix(strings.ToLower(ref), "m"); ok {
		if num, err := strconv.ParseInt(digits, 10, 64); err == nil {
			return one(ctx, q, `WHERE num = ?`, num)
		}
	}
	return one(ctx, q, `WHERE id = ?`, ref)
}

// twin finds a memory in the same place that says exactly the same.
func twin(ctx context.Context, q db.Q, m Memory) (Memory, error) {
	return one(ctx, q, `WHERE ifnull(project_id, '') = ? AND hash = ? AND state <> 'archived' AND id <> ?`,
		m.ProjectID, m.hash(), m.ID)
}

// neighbours are the memories a new one could repeat.
func neighbours(ctx context.Context, q db.Q, projectID string) ([]Memory, error) {
	return many(ctx, q, `WHERE (project_id IS NULL OR project_id = ?) AND state <> 'archived'`, projectID)
}

// threadCount is how many active memories one agent conversation saved so far.
func threadCount(ctx context.Context, q db.Q, thread string) (n int, err error) {
	err = q.QueryRowContext(ctx, `SELECT count(*) FROM memory WHERE thread_id = ? AND state <> 'archived'`, thread).Scan(&n)
	return n, db.Explain(err)
}

// insert stores m and fills in its number.
func insert(ctx context.Context, tx *sql.Tx, m *Memory) error {
	err := tx.QueryRowContext(ctx, `INSERT INTO memory
		(id, num, project_id, kind, title, summary, body, quote, state, pinned, agent, thread_id, hash, created_at, updated_at)
		VALUES (?, (SELECT ifnull(max(num), 0) + 1 FROM memory), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING num`,
		m.ID, orNull(m.ProjectID), m.Kind, m.Title, m.Summary, m.Body, orNull(m.Quote), m.State, m.Pinned,
		orNull(m.Agent), orNull(m.Thread), m.hash(), m.CreatedAt, m.UpdatedAt).Scan(&m.Num)
	if err != nil {
		return err
	}
	return index(ctx, tx, *m)
}

// index makes m findable. Archived ones stay indexed, because search leaves
// them out anyway and they may come back.
func index(ctx context.Context, tx *sql.Tx, m Memory) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_fts WHERE rowid = ?`, m.Num); err != nil {
		return err
	}
	words := func(s string) string { return strings.Join(text.Tokens(s), " ") }
	_, err := tx.ExecContext(ctx, `INSERT INTO memory_fts (rowid, title, summary, body) VALUES (?, ?, ?, ?)`,
		m.Num, words(m.Title), words(m.Summary), words(m.Body+"\n"+m.Quote))
	return err
}

func save(ctx context.Context, tx *sql.Tx, m Memory) error {
	_, err := tx.ExecContext(ctx, `UPDATE memory SET project_id = ?, kind = ?, title = ?, summary = ?, body = ?, quote = ?,
		state = ?, pinned = ?, hash = ?, updated_at = ? WHERE id = ?`,
		orNull(m.ProjectID), m.Kind, m.Title, m.Summary, m.Body, orNull(m.Quote),
		m.State, m.Pinned, m.hash(), m.UpdatedAt, m.ID)
	if err != nil {
		return err
	}
	return index(ctx, tx, m)
}

func list(ctx context.Context, q db.Q, f Filter) ([]Memory, error) {
	where, args := `WHERE state <> 'archived'`, []any{}
	if f.Archived {
		where = `WHERE state = 'archived'`
	}
	switch {
	case f.Global:
		where += ` AND project_id IS NULL`
	case f.ProjectID != "" && f.Only:
		where += ` AND project_id = ?`
		args = append(args, f.ProjectID)
	case f.ProjectID != "":
		where += ` AND (project_id IS NULL OR project_id = ?)`
		args = append(args, f.ProjectID)
	}
	if f.Personal {
		where += ` AND ` + personal
	}
	if f.Limit == 0 {
		f.Limit = -1
	}
	return many(ctx, q, where+` ORDER BY updated_at DESC, num DESC LIMIT ? OFFSET ?`, append(args, f.Limit, f.Skip)...)
}

// cameFrom is the project a global memory was in before, empty if none.
func cameFrom(ctx context.Context, q db.Q, id string) (project string, err error) {
	err = q.QueryRowContext(ctx, `SELECT json_extract(before, '$.project') FROM event
		WHERE memory_id = ? AND json_extract(before, '$.project') IS NOT NULL ORDER BY id DESC LIMIT 1`, id).Scan(&project)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return project, db.Explain(err)
}

// Stats are the numbers on the home screen.
type Stats struct{ Total, NewThisWeek, UsedThisWeek int }

func stats(ctx context.Context, q db.Q) (s Stats, err error) {
	week := time.Now().AddDate(0, 0, -7)
	err = q.QueryRowContext(ctx, `SELECT count(*), count(CASE WHEN created_at >= ? THEN 1 END),
		(SELECT ifnull(sum(n), 0) FROM use_day WHERE day > ?) FROM memory WHERE state <> 'archived'`,
		week.UnixMilli(), week.Format("2006-01-02")).Scan(&s.Total, &s.NewThisWeek, &s.UsedThisWeek)
	return s, db.Explain(err)
}

// countByProject says how many memories each project has. Global ones are under
// an empty ID.
// personal is true of a memory no team shares. Sharing is the team's business,
// but it's noted in the same database.
const personal = `id NOT IN (SELECT memory_id FROM team_memory)`

func countByProject(ctx context.Context, q db.Q, mine bool) (map[string]int, error) {
	where := `state <> 'archived'`
	if mine {
		where += ` AND ` + personal
	}
	rows, err := q.QueryContext(ctx, `SELECT ifnull(project_id, ''), count(*) FROM memory WHERE `+where+` GROUP BY 1`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// markUsed counts a read. The daily total is what "used this week" adds up.
func markUsed(ctx context.Context, tx *sql.Tx, ids []string, by Reader) error {
	now := time.Now()
	day := now.Format("2006-01-02")
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE memory SET uses = uses + 1, used_at = ? WHERE id = ?`, now.UnixMilli(), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO memory_use (memory_id, agent, project, day, at)
			SELECT id, ?, ?, ?, ? FROM memory WHERE id = ?
			ON CONFLICT DO UPDATE SET times = times + 1, at = excluded.at`, by.Agent, by.Project, day, now.UnixMilli(), id); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO use_day (day, n) VALUES (?, ?) ON CONFLICT (day) DO UPDATE SET n = n + excluded.n`, day, len(ids))
	return err
}

func uses(ctx context.Context, q db.Q, limit int) ([]Use, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.id, m.title, u.agent, u.project, u.times, u.at
		FROM memory_use u JOIN memory m ON m.id = u.memory_id ORDER BY u.at DESC, m.num DESC LIMIT ?`, limit)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []Use
	for rows.Next() {
		var u Use
		if err := rows.Scan(&u.MemoryID, &u.Title, &u.Agent, &u.Project, &u.Times, &u.At); err != nil {
			return nil, err
		}
		all = append(all, u)
	}
	return all, rows.Err()
}

// claudeManages is true for a copy of one of Claude's files while Claude's own
// memory is still switched on.
func claudeManages(ctx context.Context, q db.Q, id string) (bool, error) {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM claude_file WHERE memory_id = ?)
		AND NOT EXISTS (SELECT 1 FROM agent WHERE id = 'claude' AND state <> 'off')`, id).Scan(&yes)
	return yes, db.Explain(err)
}

func orNull(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
