package project

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zriyox/memrc/internal/db"
)

// found is what a set of aliases pointed at.
type found struct {
	project Project            // the first hit, in the order asked
	owners  map[string]Project // alias to the project it belongs to
}

// complete is true when every alias is registered to the same project, so
// there's nothing left to write.
func (f found) complete(asked int) bool {
	if f.project.ID == "" || f.project.Root == "" || len(f.owners) < asked {
		return false
	}
	for _, owner := range f.owners {
		if owner.ID != f.project.ID && owner.Root == "" {
			return false
		}
	}
	return true
}

func lookup(ctx context.Context, q db.Q, aliases []string) (found, error) {
	f := found{owners: map[string]Project{}}
	for _, alias := range aliases {
		var p Project
		var root sql.NullString
		err := q.QueryRowContext(ctx,
			`SELECT p.id, p.name, p.root FROM project_alias a JOIN project p ON p.id = a.project_id WHERE a.alias = ?`,
			alias).Scan(&p.ID, &p.Name, &root)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return found{}, db.Explain(err)
		}
		p.Root = root.String
		f.owners[alias] = p
		// Claude's name for a folder isn't unique: every Chinese character in it
		// becomes a dash. So it can claim a placeholder, but never pick between
		// two folders we've seen.
		if f.project.ID == "" && (p.Root == "" || !strings.HasPrefix(alias, "claude:")) {
			f.project = p
		}
	}
	return f, nil
}

func insert(ctx context.Context, tx *sql.Tx, p Project) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO project (id, name, root, created_at) VALUES (?, ?, ?, ?)`,
		p.ID, p.Name, sql.NullString{String: p.Root, Valid: p.Root != ""}, time.Now().UnixMilli())
	return err
}

func setRoot(ctx context.Context, tx *sql.Tx, p Project) error {
	_, err := tx.ExecContext(ctx, `UPDATE project SET name = ?, root = ? WHERE id = ?`, p.Name, p.Root, p.ID)
	return err
}

func addAlias(ctx context.Context, tx *sql.Tx, alias, id string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO project_alias (alias, project_id) VALUES (?, ?)`, alias, id)
	return err
}

// merge moves everything from one project to another. A memory both of them
// have is archived on the way, because a project can't hold it twice.
func merge(ctx context.Context, tx *sql.Tx, from, to string) error {
	for _, step := range []string{
		`UPDATE memory SET state = 'archived' WHERE project_id = ?1 AND state <> 'archived'
		   AND hash IN (SELECT hash FROM memory WHERE project_id = ?2 AND state <> 'archived')`,
		`UPDATE memory SET project_id = ?2 WHERE project_id = ?1`,
		`UPDATE project_alias SET project_id = ?2 WHERE project_id = ?1`,
		`DELETE FROM project WHERE id = ?1 AND ?2 <> ''`,
	} {
		if _, err := tx.ExecContext(ctx, step, from, to); err != nil {
			return err
		}
	}
	return nil
}

// Get returns a project by ID.
func (s *Service) Get(ctx context.Context, id string) (Project, error) {
	p := Project{ID: id}
	var root sql.NullString
	err := s.db.Read().QueryRowContext(ctx, `SELECT name, root FROM project WHERE id = ?`, id).Scan(&p.Name, &root)
	p.Root = root.String
	return p, db.Explain(err)
}

// List returns every project.
func (s *Service) List(ctx context.Context) ([]Project, error) {
	rows, err := s.db.Read().QueryContext(ctx, `SELECT id, name, ifnull(root, '') FROM project ORDER BY name, id`)
	if err != nil {
		return nil, db.Explain(err)
	}
	defer rows.Close()
	var all []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Root); err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	return all, rows.Err()
}
