// Package server is what a team's memrcs meet at. It keeps what they share and
// hands it only to those who have the repository it's about.
package server

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/teamapi"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const (
	maxBody     = 1 << 20
	backupsKept = 7
	connections = 4
)

// Options are the ways to run one.
type Options struct {
	Public   bool   // answer anyone, not just this network
	Password string // sets it; empty keeps the one there is
	Moved    string // the new address, if it moved
}

// Server is a running one.
type Server struct {
	db    *db.DB
	dir   string
	opts  Options
	key   ed25519.PrivateKey
	hub   hub
	tries tries
	turn  sync.Mutex // held while writing
}

// ErrNeedsPassword means it would be open to the whole internet.
var ErrNeedsPassword = errors.New("a public server needs a password: add --password")

// Open opens the data in dir, creating it the first time.
func Open(dir string, o Options) (*Server, error) {
	dir, err := filepath.Abs(dir) // SQLite wants to know exactly where
	if err != nil {
		return nil, err
	}
	d, err := db.OpenWith(filepath.Join(dir, "team.db"), migrationFiles)
	if err != nil {
		return nil, err
	}
	d.Limit(connections)
	s := &Server{db: d, dir: dir, opts: o}
	if err := s.prepare(context.Background()); err != nil {
		d.Close()
		return nil, err
	}
	return s, nil
}

func (s *Server) prepare(ctx context.Context) error {
	if s.db.ReadOnly() {
		return db.ErrReadOnly
	}
	var err error
	if s.key, err = s.signingKey(ctx); err != nil {
		return err
	}
	if s.opts.Password != "" {
		if err := s.setPassword(ctx, s.opts.Password); err != nil {
			return err
		}
	}
	if has, err := s.hasPassword(ctx); err != nil || has || !s.opts.Public {
		return err
	}
	return ErrNeedsPassword
}

// Close releases everything.
func (s *Server) Close() error { return s.db.Close() }

// tx writes. SQLite lets in one writer at a time and makes the rest guess when
// it's their turn; some give up. Waiting in line is fairer.
func (s *Server) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	s.turn.Lock()
	defer s.turn.Unlock()
	return s.db.Tx(ctx, fn)
}

// Backup makes today's copy, if there isn't one yet.
func (s *Server) Backup(ctx context.Context) error {
	_, err := s.db.BackupDaily(ctx, filepath.Join(s.dir, "backup"), backupsKept)
	return err
}

// Handler answers requests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/hello", s.open(s.hello))
	mux.HandleFunc("POST /v1/known", s.open(s.known))
	mux.HandleFunc("POST /v1/join", s.open(s.join))
	mux.HandleFunc("POST /v1/unlock", s.open(s.unlock))
	mux.HandleFunc("POST /v1/sync", s.members(s.sync))
	mux.HandleFunc("POST /v1/watch", s.watch)
	mux.HandleFunc("PUT /v1/items", s.members(s.put))
	mux.HandleFunc("GET /v1/members", s.members(s.listMembers))
	mux.HandleFunc("PUT /v1/members/{id}", s.members(s.rename))
	mux.HandleFunc("GET /v1/repos", s.members(s.listRepos))
	mux.HandleFunc("PUT /v1/repos", s.members(s.bindRepo))
	mux.HandleFunc("DELETE /v1/repos/{id}", s.admins(s.unbindRepo))
	mux.HandleFunc("PUT /v1/orgs/{name}", s.admins(s.bindOrg))
	mux.HandleFunc("DELETE /v1/orgs/{name}", s.admins(s.unbindOrg))
	mux.HandleFunc("PUT /v1/admin/{id}", s.admins(s.handOver))
	mux.HandleFunc("DELETE /v1/members/{id}", s.admins(s.removeMember))
	return s.guard(mux)
}

// failure is an error the other side should know about.
type failure struct {
	status int
	code   string
	item   *teamapi.Item
}

func (f failure) Error() string { return f.code }

var (
	errBad      = failure{status: http.StatusBadRequest, code: "bad"}
	errToken    = failure{status: http.StatusUnauthorized, code: "token"}
	errPassword = failure{status: http.StatusForbidden, code: "password"}
	errAdmin    = failure{status: http.StatusForbidden, code: "admin"}
	errOutside  = failure{status: http.StatusForbidden, code: "outside"}
	errNotFound = failure{status: http.StatusNotFound, code: "missing"}
	errTooMany  = failure{status: http.StatusTooManyRequests, code: "slow"}
	errSecret   = failure{status: http.StatusUnprocessableEntity, code: "secret"}
	errPersonal = failure{status: http.StatusUnprocessableEntity, code: "personal"}
)

// answer does the work for a request and says what to reply.
type answer func(r *http.Request, m member) (any, error)

// open is for requests that take no token.
func (s *Server) open(fn answer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := fn(r, member{})
		reply(w, out, err)
	}
}

// members is for requests from people on the team.
func (s *Server) members(fn answer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := s.who(r)
		if err != nil {
			reply(w, nil, err)
			return
		}
		out, err := fn(r, m)
		reply(w, out, err)
	}
}

// admins is for requests only the admin may make.
func (s *Server) admins(fn answer) http.HandlerFunc {
	return s.members(func(r *http.Request, m member) (any, error) {
		if !m.admin {
			return nil, errAdmin
		}
		return fn(r, m)
	})
}

func reply(w http.ResponseWriter, out any, err error) {
	status := http.StatusOK
	if err != nil {
		f := failure{status: http.StatusInternalServerError, code: "broken"}
		if !errors.As(err, &f) {
			if errors.Is(err, db.ErrBusy) {
				f = failure{status: http.StatusServiceUnavailable, code: "busy"}
			}
			log.Print(err)
		}
		status, out = f.status, teamapi.Problem{Code: f.code, Item: f.item}
	}
	if out == nil {
		out = struct{}{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(out)
}

// read takes in what was sent. It refuses anything it doesn't know, so nothing
// gets here that nobody looks at.
func read(r *http.Request, into any) error {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return errBad // a web page can't send this without asking first
	}
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBody))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return errBad
	}
	return nil
}

func now() int64 { return time.Now().UnixMilli() }
