package secret

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/core/event"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/vault"
)

const (
	oldKept   = 7 * 24 * time.Hour
	guessKept = 24 * time.Hour
)

// Service keeps keys.
type Service struct {
	db    *db.DB
	cache *vault.Vault
}

// New makes a Service.
func New(d *db.DB) *Service { return &Service{db: d} }

// vault unlocks things. A missing master key is only replaced by a new one when
// there's nothing yet that the old one locked.
func (s *Service) vault(ctx context.Context) (*vault.Vault, error) {
	if s.cache != nil {
		return s.cache, nil
	}
	used, err := anyLocked(ctx, s.db.Read())
	if err != nil {
		return nil, err
	}
	v, err := vault.Load(home.KeyFile(), !used && !s.db.ReadOnly())
	if err != nil {
		return nil, err
	}
	s.cache = v
	return v, nil
}

func bind(secretID, param string) string { return secretID + "|" + param }

// Save stores a service's parameters, adding to it if it's already there. A new
// value for a parameter that has one replaces it.
func (s *Service) Save(ctx context.Context, name string, inputs []Input, by By) (Secret, error) {
	name, err := cleanName(name)
	if err != nil {
		return Secret{}, err
	}
	if len(inputs) == 0 {
		return Secret{}, errors.New("nothing to save; add --param NAME=@k1")
	}
	for _, in := range inputs {
		if err := in.check(); err != nil {
			return Secret{}, err
		}
	}
	if s.db.ReadOnly() {
		return s.queueSave(ctx, name, inputs, by)
	}
	v, err := s.vault(ctx)
	if err != nil {
		return Secret{}, err
	}
	by.Agent = who(by.Agent)
	var names []string
	for _, in := range inputs {
		names = append(names, in.Name)
	}
	var id string
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		values, err := takeGuesses(ctx, tx, v, inputs)
		if err != nil {
			return err
		}
		defer wipe(values)
		if by.Note, err = cleanNote(by.Note, values...); err != nil {
			return err
		}
		var fresh bool
		if id, fresh, err = ensure(ctx, tx, name); err != nil {
			return err
		}
		for i, in := range inputs {
			if err := s.put(ctx, tx, v, id, in, values[i], by.Agent); err != nil {
				return err
			}
		}
		if fresh {
			if _, err := event.Record(ctx, tx, event.Event{Kind: "key_add", Actor: by.Agent, Note: name}); err != nil {
				return err
			}
		}
		return recordUse(ctx, tx, id, by, names, time.Now().UnixMilli())
	})
	if err != nil {
		return Secret{}, err
	}
	return s.get(ctx, id)
}

// takeGuesses gets the value of every secret input, nil for plain ones.
func takeGuesses(ctx context.Context, tx *sql.Tx, v *vault.Vault, inputs []Input) ([][]byte, error) {
	values := make([][]byte, len(inputs))
	for i, in := range inputs {
		switch {
		case in.Guess != 0:
			value, err := guessValue(ctx, tx, v, in.Guess)
			if err != nil {
				return nil, fmt.Errorf("k%d: %w", in.Guess, err)
			}
			values[i] = value
		case len(in.Value) > 0:
			values[i] = in.Value
		case in.Plain == "":
			return nil, fmt.Errorf("%s is empty", in.Name)
		}
	}
	return values, nil
}

// put stores one parameter.
func (s *Service) put(ctx context.Context, tx *sql.Tx, v *vault.Vault, id string, in Input, value []byte, actor string) error {
	old, err := param(ctx, tx, id, in.Name)
	if err != nil && !errors.Is(err, ErrNoParam) {
		return err
	}
	had := err == nil
	if value == nil {
		if had && old.secret() {
			return fmt.Errorf("%s is secret already, so it can't be given in the open", in.Name)
		}
		return savePlain(ctx, tx, id, in.Name, in.Plain)
	}
	print := v.Fingerprint(value)
	defer dropGuess(ctx, tx, print)
	owner, err := ownerOf(ctx, tx, print)
	if err != nil {
		return err
	}
	if owner.secretID == id && owner.name == in.Name || had && old.sameSecret == owner.secretID && old.sameName == owner.name && owner.name != "" {
		return nil
	}
	if had && old.secret() {
		if _, err := s.swap(ctx, tx, v, swapping{id: id, param: in.Name, value: value}); err != nil {
			return err
		}
		return noteReplaced(ctx, tx, id, actor, 0)
	}
	if owner.name != "" {
		return savePointer(ctx, tx, id, in.Name, owner)
	}
	return saveCipher(ctx, tx, id, in.Name, v.Seal(value, bind(id, in.Name)), print)
}

// List returns every key, the most recently used first.
func (s *Service) List(ctx context.Context) ([]Secret, error) {
	ids, err := allIDs(ctx, s.db.Read())
	if err != nil {
		return nil, err
	}
	var out []Secret
	for _, id := range ids {
		x, err := s.get(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// Get returns one key by name or ID.
func (s *Service) Get(ctx context.Context, ref string) (Secret, error) {
	id, err := idOf(ctx, s.db.Read(), ref)
	if err != nil {
		return Secret{}, err
	}
	return s.get(ctx, id)
}

// Trace returns what a key was used for, newest first.
func (s *Service) Trace(ctx context.Context, ref string) ([]Use, error) {
	id, err := idOf(ctx, s.db.Read(), ref)
	if err != nil {
		return nil, err
	}
	return uses(ctx, s.db.Read(), id)
}

// Rename gives a key another name.
func (s *Service) Rename(ctx context.Context, ref, to string) error {
	to, err := cleanName(to)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		id, err := idOf(ctx, tx, ref)
		if err != nil {
			return err
		}
		return rename(ctx, tx, id, to)
	})
}

// Delete removes a key for good. Another that shares its value keeps it.
func (s *Service) Delete(ctx context.Context, ref, actor string) error {
	v, err := s.vault(ctx)
	if err != nil && !errors.Is(err, vault.ErrNoKey) {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		id, err := idOf(ctx, tx, ref)
		if err != nil {
			return err
		}
		params, err := params(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, p := range params {
			if err := s.handOver(ctx, tx, v, p); err != nil {
				return err
			}
		}
		name, err := remove(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = event.Record(ctx, tx, event.Event{Kind: "key_delete", Actor: actor, Note: name})
		return err
	})
}

// handOver gives a value to one of the others that share it, so this one can
// change or go.
func (s *Service) handOver(ctx context.Context, tx *sql.Tx, v *vault.Vault, p row) error {
	if p.cipher == nil {
		return nil
	}
	heirs, err := pointersTo(ctx, tx, p.secretID, p.name)
	if err != nil || len(heirs) == 0 {
		return err
	}
	if v == nil {
		return vault.ErrNoKey
	}
	value, err := v.Open(p.cipher, bind(p.secretID, p.name))
	if err != nil {
		return err
	}
	defer wipe([][]byte{value})
	// One inside the same key may be about to go with it.
	sort.SliceStable(heirs, func(i, j int) bool { return heirs[i].secretID != p.secretID && heirs[j].secretID == p.secretID })
	heir := heirs[0]
	// The unique index allows one owner at a time, so the old one lets go first.
	if err := saveCipher(ctx, tx, p.secretID, p.name, p.cipher, v.Fingerprint([]byte(uuid.NewString()))); err != nil {
		return err
	}
	if err := saveCipher(ctx, tx, heir.secretID, heir.name, v.Seal(value, bind(heir.secretID, heir.name)), p.fingerprint); err != nil {
		return err
	}
	for _, other := range heirs[1:] {
		if err := savePointer(ctx, tx, other.secretID, other.name, heir); err != nil {
			return err
		}
	}
	return nil
}

// RecoveryCode is what unlocks everything on another computer.
func (s *Service) RecoveryCode(ctx context.Context) (string, error) {
	v, err := s.vault(ctx)
	if err != nil {
		return "", err
	}
	return v.RecoveryCode(), nil
}

// Restore puts a recovery code to use, after making sure it's the right one.
func (s *Service) Restore(ctx context.Context, code string) error {
	v, err := vault.FromCode(code)
	if err != nil {
		return err
	}
	p, err := anyCipher(ctx, s.db.Read())
	if err != nil {
		return err
	}
	if p.cipher != nil {
		if _, err := v.Open(p.cipher, bind(p.secretID, p.name)); err != nil {
			return errors.New("that's a recovery code, but not for these keys")
		}
	}
	if s.cache, err = vault.Restore(home.KeyFile(), code); err != nil {
		return fmt.Errorf("save the master key: %w", err)
	}
	return nil
}

func who(agent string) string {
	if agent == "" {
		return "you"
	}
	return agent
}

func wipe(values [][]byte) {
	for _, v := range values {
		clear(v)
	}
}
