package secret

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/zriyox/memrc/internal/keys"
	"github.com/zriyox/memrc/internal/vault"
)

// Guess is something in a message that looks like a key.
type Guess struct {
	ID     int64  // a k-number, 0 if we have it already
	Length int    // in characters
	Have   string // "name PARAM" when it's one we have
	Old    bool   // it's a value that was replaced since
}

// Ref is how agents refer to it.
func (g Guess) Ref() string { return fmt.Sprintf("k%d", g.ID) }

// Guess looks for keys in what someone typed. New ones are locked away for a
// day, until an agent says what they are.
func (s *Service) Guess(ctx context.Context, message, agent string) ([]Guess, error) {
	found := keys.Find(message)
	if len(found) == 0 {
		return nil, nil
	}
	v, err := s.vault(ctx)
	if err != nil {
		return nil, err
	}
	var out []Guess
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if err := expire(ctx, tx); err != nil {
			return err
		}
		for _, value := range found {
			g, err := guess(ctx, tx, v, []byte(value), who(agent))
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return nil
	})
	return out, err
}

func guess(ctx context.Context, tx *sql.Tx, v *vault.Vault, value []byte, agent string) (Guess, error) {
	g := Guess{Length: len([]rune(string(value)))}
	print := v.Fingerprint(value)
	owner, err := ownerOf(ctx, tx, print)
	if err != nil {
		return g, err
	}
	if owner.name != "" {
		err := tx.QueryRowContext(ctx, `SELECT name FROM secret WHERE id = ?`, owner.secretID).Scan(&g.Have)
		g.Have += " " + owner.name
		return g, err
	}
	err = tx.QueryRowContext(ctx, `SELECT s.name || ' ' || o.name FROM secret_old o JOIN secret s ON s.id = o.secret_id
		WHERE o.fingerprint = ?`, print).Scan(&g.Have)
	if err == nil {
		g.Old = true
		return g, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return g, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO secret_guess (cipher, fingerprint, agent, gone_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (fingerprint) DO UPDATE SET gone_at = excluded.gone_at RETURNING id`,
		v.Seal(value, guessBind(print)), print, agent, time.Now().Add(guessKept).UnixMilli()).Scan(&g.ID)
	return g, err
}

func guessBind(fingerprint []byte) string { return fmt.Sprintf("guess|%x", fingerprint) }

func guessValue(ctx context.Context, tx *sql.Tx, v *vault.Vault, id int64) ([]byte, error) {
	var cipher, print []byte
	err := tx.QueryRowContext(ctx, `SELECT cipher, fingerprint FROM secret_guess WHERE id = ? AND gone_at > ?`,
		id, time.Now().UnixMilli()).Scan(&cipher, &print)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoGuess
	}
	if err != nil {
		return nil, err
	}
	return v.Open(cipher, guessBind(print))
}

func dropGuess(ctx context.Context, tx *sql.Tx, fingerprint []byte) {
	tx.ExecContext(ctx, `DELETE FROM secret_guess WHERE fingerprint = ?`, fingerprint)
}

// expire throws away guesses nobody claimed and replaced values past their week.
func expire(ctx context.Context, tx *sql.Tx) error {
	now := time.Now().UnixMilli()
	for _, step := range []string{
		`DELETE FROM secret_guess WHERE gone_at <= ?`,
		`DELETE FROM secret_file WHERE (secret_id, name, rev) IN (SELECT secret_id, name, rev FROM secret_old WHERE gone_at <= ?)`,
		`DELETE FROM secret_old WHERE gone_at <= ?`,
	} {
		if _, err := tx.ExecContext(ctx, step, now); err != nil {
			return err
		}
	}
	return nil
}
