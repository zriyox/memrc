package memory

import (
	"context"
	"database/sql"

	"github.com/zriyox/memrc/internal/db"
)

// Reindex rebuilds the search index from scratch and says how many memories
// are in it.
func (s *Service) Reindex(ctx context.Context) (n int, err error) {
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		all, err := many(ctx, tx, ``)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM memory_fts`); err != nil {
			return err
		}
		for _, m := range all {
			if err := index(ctx, tx, m); err != nil {
				return err
			}
		}
		n = len(all)
		return nil
	})
	return n, err
}

// Unindexed counts the memories search can't find. It's above zero after an
// upgrade from before there was an index.
func (s *Service) Unindexed(ctx context.Context) (n int, err error) {
	err = s.db.Read().QueryRowContext(ctx,
		`SELECT (SELECT count(*) FROM memory) - (SELECT count(*) FROM memory_fts)`).Scan(&n)
	return n, db.Explain(err)
}
