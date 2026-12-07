package secret

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
	"github.com/zriyox/memrc/internal/inbox"
)

// SaveKind marks inbox notes that say what a key is called.
const SaveKind = "key-save"

// ErrValueInSandbox means a key's value would have to leave the sandbox unlocked.
var ErrValueInSandbox = errors.New("this sandbox can only save keys the user pasted into the chat; use @k1")

// saveNote is a key waiting to be named. The value isn't in it: it's locked away
// already, and Guess says which one it is.
type saveNote struct {
	Kind, Name string
	Inputs     []Input
	By         By
}

// queueSave leaves a note about a key for a run that can write.
func (s *Service) queueSave(ctx context.Context, name string, inputs []Input, by By) (Secret, error) {
	x := Secret{Name: name}
	for _, in := range inputs {
		if len(in.Value) > 0 {
			return Secret{}, ErrValueInSandbox
		}
		if in.Guess != 0 {
			var n int
			if err := s.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM secret_guess WHERE id = ?`, in.Guess).Scan(&n); err != nil || n == 0 {
				return Secret{}, errors.Join(ErrNoGuess, err)
			}
		}
		x.Params = append(x.Params, Param{Name: in.Name, Secret: in.Guess != 0, Plain: in.Plain})
	}
	note, err := cleanNote(by.Note)
	if err != nil {
		return Secret{}, err
	}
	by.Note = note
	body, err := json.Marshal(saveNote{SaveKind, name, inputs, by})
	if err != nil {
		return Secret{}, err
	}
	if inbox.Put(home.Inbox(), body) != nil {
		return Secret{}, db.ErrReadOnly
	}
	return x, nil
}

// takeSave stores a key that was named in a sandbox.
func (s *Service) takeSave(ctx context.Context, body []byte) error {
	var n saveNote
	if json.Unmarshal(body, &n) != nil {
		return inbox.Bad
	}
	for _, in := range n.Inputs {
		if len(in.Value) > 0 {
			return inbox.Bad
		}
	}
	_, err := s.Save(ctx, n.Name, n.Inputs, n.By)
	if err != nil && !errors.Is(err, db.ErrBusy) && ctx.Err() == nil {
		return inbox.Bad
	}
	return err
}
