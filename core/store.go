package core

import (
	"context"
	"database/sql"
	"errors"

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
