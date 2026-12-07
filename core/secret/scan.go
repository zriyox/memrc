package secret

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/zriyox/memrc/internal/chats"
	"github.com/zriyox/memrc/internal/keys"
	"github.com/zriyox/memrc/internal/text"
	"github.com/zriyox/memrc/internal/vault"
)

// ScanResult is what looking through old conversations turned up.
type ScanResult struct {
	Found  int // keys that are new
	Files  int // conversations read
	Named  int // keys from before that have a name now
	Broken int // ones that couldn't be
}

// ScanOptions is what a scan needs to know.
type ScanOptions struct {
	Unnamed  string                  // what to call keys when there's no telling, like "Unnamed key"
	Project  func(dir string) string // names the project a folder is in
	Progress func(done, all int)
}

// Scan looks through old conversations for keys the user sent. It picks up
// where it left off, and can be stopped any time.
func (s *Service) Scan(ctx context.Context, files []chats.File, o ScanOptions) (ScanResult, error) {
	v, err := s.vault(ctx)
	if err != nil {
		return ScanResult{}, err
	}
	c := &scanner{s: s, v: v, ScanOptions: o, places: map[string]string{}}
	if c.redo, err = s.stale(ctx); err != nil {
		return c.result, err
	}
	// One that isn't there now may have been deleted, and has to stay that way.
	if len(c.redo) > 0 {
		var deleted int
		if err := s.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM event WHERE kind = 'key_delete'`).Scan(&deleted); err != nil {
			return c.result, err
		}
		c.missed = deleted == 0
	}
	for i, f := range files {
		if ctx.Err() != nil {
			return c.result, ctx.Err()
		}
		o.Progress(i, len(files))
		err := c.file(ctx, f)
		if errors.Is(err, errBroken) && ctx.Err() == nil {
			c.result.Broken++
			continue
		}
		if err != nil {
			return c.result, err
		}
		c.result.Files++
	}
	o.Progress(len(files), len(files))
	return c.result, s.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO scan_mark (path, done) VALUES (?, 1) ON CONFLICT DO NOTHING`, parsed)
		return err
	})
}

// parsed is in scan_mark once everything has been read by a version that tells
// passwords, servers and the like apart.
const parsed = "parsed"

// stale lists keys found by an older version. They're the ones whose value has
// no name.
func (s *Service) stale(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	var done int
	err := s.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM scan_mark WHERE path = ?`, parsed).Scan(&done)
	if err != nil || done > 0 {
		return out, err
	}
	all, err := s.List(ctx)
	for _, x := range all {
		for _, p := range x.Params {
			if p.Name == Unknown && p.Secret {
				out[x.ID] = true
			}
		}
	}
	return out, err
}

// errBroken means a conversation can't be read. The others still can.
var errBroken = errors.New("can't read an old conversation")

// sent is a key someone sent.
type sent struct {
	value   []byte
	note    string
	project string
	at      int64
	old     bool // an earlier scan has seen it
	hint    hint
	message int64 // which one it was in
}

type scanner struct {
	ScanOptions
	s        *Service
	v        *vault.Vault
	places   map[string]string
	redo     map[string]bool   // keys to start over with: true until their history is cleared
	together map[string]string // keys from one message for one thing: message and name to ID
	missed   bool              // there may be ones an earlier version didn't see
	result   ScanResult
}

func (c *scanner) file(ctx context.Context, f chats.File) error {
	var mark int64
	err := c.s.db.Read().QueryRowContext(ctx, `SELECT done FROM scan_mark WHERE path = ?`, f.Path).Scan(&mark)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if mark == f.Size && len(c.redo) == 0 {
		return nil
	}
	from := mark
	if mark > f.Size || f.Packed() || len(c.redo) > 0 {
		from = 0
	}
	var all []sent
	done, err := chats.Read(ctx, f, from, func(m chats.Message) error {
		for _, value := range keys.Find(m.Text) {
			h, where := hintFor(m.Text, value), c.place(m.Dir)
			if h.name == "" {
				h.name = where // better than nothing
			}
			old := m.End <= mark && mark <= f.Size && !f.Packed() || f.Packed() && mark == f.Size
			all = append(all, sent{[]byte(value), excerpt(m.Text, value), where, m.At.UnixMilli(), old, h, m.End})
		}
		return nil
	})
	if err != nil {
		return errors.Join(errBroken, err)
	}
	var found, renamed int
	err = c.s.db.Tx(ctx, func(tx *sql.Tx) error {
		found, renamed = 0, 0
		c.together = map[string]string{}
		for _, x := range all {
			fresh, better, err := c.keep(ctx, tx, f.Agent, x)
			if err != nil {
				return err
			}
			if fresh {
				found++
			}
			if better {
				renamed++
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO scan_mark (path, done) VALUES (?, ?) ON CONFLICT (path) DO UPDATE SET done = excluded.done`, f.Path, done)
		return err
	})
	c.result.Found, c.result.Named = c.result.Found+found, c.result.Named+renamed
	return err
}

func (c *scanner) place(dir string) string {
	name, ok := c.places[dir]
	if !ok {
		name = c.Project(dir)
		c.places[dir] = name
	}
	return name
}

// around is how much of a message to keep on either side of a key, in characters.
const around = 32

// excerpt is the part of a message that a key was in, without the key.
func excerpt(message, value string) string {
	s := text.OneLine(keys.Hide(message))
	if strings.Contains(s, value) {
		return "***" // never mind the rest
	}
	r := []rune(s)
	at := len([]rune(s[:max(0, strings.Index(s, "***"))]))
	from, to := max(0, at-around), min(len(r), at+around+3)
	out := string(r[from:to])
	if from > 0 {
		out = "…" + out
	}
	if to < len(r) {
		out += "…"
	}
	return text.Clip(out, MaxNote)
}

func (c *scanner) keep(ctx context.Context, tx *sql.Tx, agent string, x sent) (fresh, renamed bool, err error) {
	print := c.v.Fingerprint(x.value)
	owner, err := ownerOf(ctx, tx, print)
	if err != nil {
		return false, false, err
	}
	id := owner.secretID
	if id == "" {
		// A value that has been replaced belongs to its key's past.
		err = tx.QueryRowContext(ctx, `SELECT secret_id FROM secret_old WHERE fingerprint = ?`, print).Scan(&id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, false, err
		}
	}
	if id == "" {
		if id, err = c.mend(ctx, tx, x, print); err != nil {
			return false, false, err
		}
	}
	first, again := c.redo[id]
	if x.old && !again && (id != "" || !c.missed) {
		return false, false, nil // someone deleted it, or it's been counted
	}
	if again && first {
		c.redo[id] = false
		if _, err := tx.ExecContext(ctx, `DELETE FROM secret_use WHERE secret_id = ?`, id); err != nil {
			return false, false, err
		}
	}
	if id == "" {
		fresh = true
		if id, err = c.add(ctx, tx, x, print); err != nil {
			return false, false, err
		}
	}
	if renamed, err = christen(ctx, tx, id, x.hint); err != nil {
		return false, false, err
	}
	if fresh || again {
		if err := details(ctx, tx, c.v, id, x); err != nil {
			return false, false, err
		}
	}
	return fresh, renamed, recordUse(ctx, tx, id, By{Agent: agent, Project: x.project, Note: x.note}, nil, x.at)
}

// add makes an entry for a key, or adds it to the one it came with.
func (c *scanner) add(ctx context.Context, tx *sql.Tx, x sent, print []byte) (string, error) {
	group := fmt.Sprint(x.message, " ", x.hint.name)
	id, name := c.together[group], x.hint.param
	if id != "" {
		if _, err := param(ctx, tx, id, name); !errors.Is(err, ErrNoParam) {
			id = ""
		}
	}
	if id == "" {
		var err error
		if id, err = newKey(ctx, tx, x.hint.name, c.Unnamed, x.at); err != nil {
			return "", err
		}
		if x.hint.name != "" {
			c.together[group] = id
		}
	}
	if c.missed {
		c.redo[id] = false
	}
	dropGuess(ctx, tx, print)
	return id, saveCipher(ctx, tx, id, name, c.v.Seal(x.value, bind(id, name)), print)
}

// mend finds a key that an older version only saved the start of, and completes
// it. It stopped at brackets and the like.
func (c *scanner) mend(ctx context.Context, tx *sql.Tx, x sent, print []byte) (string, error) {
	if len(c.redo) == 0 {
		return "", nil
	}
	full := string(x.value)
	for i := 6; i < len(full); i++ {
		if strings.IndexByte(",;()<>{}[].:!?", full[i]) < 0 {
			continue
		}
		owner, err := ownerOf(ctx, tx, c.v.Fingerprint([]byte(full[:i])))
		if err != nil {
			return "", err
		}
		if _, stale := c.redo[owner.secretID]; !stale {
			continue
		}
		return owner.secretID, saveCipher(ctx, tx, owner.secretID, owner.name, c.v.Seal(x.value, bind(owner.secretID, owner.name)), print)
	}
	return "", nil
}
