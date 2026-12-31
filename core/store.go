package core

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/db"
)

// Version changes whenever anything worth showing does.
func (a *App) Version(ctx context.Context) (v string, err error) {
	err = a.DB.Read().QueryRowContext(ctx, `SELECT printf('%d.%d.%d.%d.%d.%d.%d.%d.%s',
		(SELECT ifnull(max(id), 0) FROM event),
		(SELECT count(*) FROM memory),
		(SELECT ifnull(sum(n), 0) FROM use_day),
		(SELECT count(*) + ifnull(sum(times), 0) FROM secret_use),
		(SELECT ifnull(sum(rev), 0) + count(*) FROM secret),
		(SELECT ifnull(max(updated_at), 0) FROM secret),
		(SELECT count(*) + ifnull(sum(rev), 0) FROM team_item),
		(SELECT count(*) FROM team_repo) * 1000 + (SELECT count(*) FROM team),
		(SELECT ifnull(group_concat(id || state), '') FROM agent))`).Scan(&v)
	return v, db.Explain(err)
}

// Setting returns a saved setting, empty if there's none.
func (a *App) Setting(ctx context.Context, key string) (v string, err error) {
	err = a.DB.Read().QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, db.Explain(err)
}

// SaveSetting saves a setting.
func (a *App) SaveSetting(ctx context.Context, key, value string) error {
	return a.DB.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
		return err
	})
}

// LocalChange is a memory changed on this computer since a session last looked.
type LocalChange struct {
	EventID int64
	Memory  memory.Memory
	Gone    bool
}

// NewestEvent returns the latest event number, or 0 when nothing happened yet.
func (a *App) NewestEvent(ctx context.Context) (id int64, err error) {
	err = a.DB.Read().QueryRowContext(ctx, `SELECT ifnull(max(id), 0) FROM event`).Scan(&id)
	return id, db.Explain(err)
}

// LocalNews lists memories in projectID (plus global ones) changed on this
// computer after the given event. What came from a team server is reported by
// News instead.
func (a *App) LocalNews(ctx context.Context, after int64, projectID string) ([]LocalChange, error) {
	rows, err := a.DB.Read().QueryContext(ctx, `
		SELECT e.id, m.id, EXISTS (SELECT 1 FROM event old WHERE old.memory_id = m.id AND old.id <= ?1)
		FROM event e JOIN memory m ON m.id = e.memory_id
		WHERE e.id IN (SELECT max(id) FROM event WHERE id > ?1 AND memory_id IS NOT NULL GROUP BY memory_id)
		AND e.actor NOT LIKE ?2 || '%'
		AND e.kind NOT IN ('pin', 'demand')
		AND (m.project_id IS NULL OR (?3 <> '' AND m.project_id = ?3))
		ORDER BY e.id`, after, team.Colleague, projectID)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	type hit struct {
		eventID int64
		memID   string
		existed bool
	}
	var hits []hit
	for rows.Next() {
		var h hit
		if err := rows.Scan(&h.eventID, &h.memID, &h.existed); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, db.Explain(err)
	}
	var out []LocalChange
	for _, h := range hits {
		m, err := a.Memories.Get(ctx, h.memID)
		if err != nil {
			return nil, err
		}
		gone := m.State == memory.Archived
		if gone && !h.existed {
			continue
		}
		out = append(out, LocalChange{EventID: h.eventID, Memory: m, Gone: gone})
	}
	return out, nil
}
