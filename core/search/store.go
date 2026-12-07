package search

import (
	"context"
	"fmt"

	"github.com/zriyox/memrc/internal/db"
)

// match runs an FTS query. A hit in the title counts four times one in the
// body, and one in the summary twice. Where a memory is from has to count before
// the cut, or a common word could fill the list with other projects.
func (s *Service) match(ctx context.Context, query, here string, limit int) ([]Hit, error) {
	rows, err := s.db.Read().QueryContext(ctx, `SELECT m.id, -bm25(memory_fts, 4, 2, 1) * CASE
			WHEN ?2 = '' OR m.project_id = ?2 THEN ?3 WHEN m.project_id IS NULL THEN ?4 ELSE ?5 END AS score
		FROM memory_fts JOIN memory m ON m.num = memory_fts.rowid
		WHERE memory_fts MATCH ?1 AND m.state <> 'archived'
		ORDER BY score DESC, m.updated_at DESC LIMIT ?6`, query, here, fromHere, fromGlobal, fromOthers, limit)
	if err != nil {
		return nil, fmt.Errorf("search: %w", db.Explain(err))
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.Memory.ID, &h.Score); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, db.Explain(err)
	}
	rows.Close()
	for i := range hits {
		if hits[i].Memory, err = s.memories.Get(ctx, hits[i].Memory.ID); err != nil {
			return nil, err
		}
	}
	return hits, nil
}
