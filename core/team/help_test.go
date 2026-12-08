package team

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/server"
)

var ctx = context.Background()

// world is a place with team servers, code and people in it.
type world struct{ t *testing.T }

func newWorld(t *testing.T) world {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MEMRC_INBOX", t.TempDir())
	return world{t}
}

// host is a running server that can be stopped and started.
type host struct {
	w    world
	dir  string
	url  string
	s    *server.Server
	http *httptest.Server
	asks atomic.Int64
	slow chan struct{} // if set, nobody gets an answer until it's closed
}

func (w world) host() *host { return w.hostIn(w.t.TempDir(), server.Options{}, "") }

func (w world) hostIn(dir string, o server.Options, addr string) *host {
	w.t.Helper()
	h := &host{w: w, dir: dir}
	h.start(o, addr)
	w.t.Cleanup(h.stop)
	return h
}

func (h *host) start(o server.Options, addr string) {
	h.w.t.Helper()
	var err error
	if h.s, err = server.Open(h.dir, o); err != nil {
		h.w.t.Fatal(err)
	}
	inner := h.s.Handler()
	h.http = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.asks.Add(1)
		if stuck := h.slow; stuck != nil {
			select {
			case <-stuck:
			case <-r.Context().Done():
				return
			}
		}
		inner.ServeHTTP(w, r)
	}))
	if addr != "" {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			h.w.t.Fatal(err)
		}
		h.http.Listener.Close()
		h.http.Listener = l
	}
	h.http.Start()
	h.url = h.http.URL
}

func (h *host) stop() {
	if h.slow != nil {
		close(h.slow)
		h.slow = nil
	}
	if h.http != nil {
		h.http.CloseClientConnections()
		h.http.Close()
		h.s.Close()
		h.http = nil
	}
}

func (h *host) addr() string { return strings.TrimPrefix(h.url, "http://") }

func (w world) git(dir string, args ...string) {
	w.t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := c.CombinedOutput(); err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// code makes a repository and returns the folder it's in.
func (w world) code(name, remote string) string {
	w.t.Helper()
	dir := filepath.Join(w.t.TempDir(), name)
	os.MkdirAll(filepath.Join(dir, "src"), 0o700)
	os.WriteFile(filepath.Join(dir, "src", "price.go"), []byte("package "+name+" // "+remote), 0o600)
	w.git(dir, "init", "-q", "-b", "main")
	w.git(dir, "add", "-A")
	w.git(dir, "commit", "-qm", "first in "+dir)
	if remote != "" {
		w.git(dir, "remote", "add", "origin", remote)
	}
	return dir
}

// clone is someone else's copy of it.
func (w world) clone(from, name, remote string) string {
	w.t.Helper()
	dir := filepath.Join(w.t.TempDir(), name)
	if out, err := exec.Command("git", "clone", "-q", from, dir).CombinedOutput(); err != nil {
		w.t.Fatalf("%v %s", err, out)
	}
	w.git(dir, "remote", "set-url", "origin", remote)
	return dir
}

// person is someone with a memrc.
type person struct {
	w    world
	name string
	*Service
	mem *memory.Service
	pro *project.Service
	db  *db.DB
}

func (w world) person(name string) person {
	w.t.Helper()
	d, err := db.Open(filepath.Join(w.t.TempDir(), "memrc.db"))
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { d.Close() })
	pro := project.New(d)
	return person{w, name, New(d, pro), memory.New(d), pro, d}
}

func (p person) joins(h *host) Team {
	p.w.t.Helper()
	tm, err := p.Join(ctx, h.url, p.name, "", "")
	if err != nil {
		p.w.t.Fatalf("%s joining: %v", p.name, err)
	}
	return tm
}

func (p person) in(dir string) project.Project {
	p.w.t.Helper()
	got, err := p.pro.Resolve(ctx, dir)
	if err != nil || got == nil {
		p.w.t.Fatalf("%s in %s: %v", p.name, dir, err)
	}
	return *got
}

func (p person) binds(tm Team, dir string) project.Project {
	p.w.t.Helper()
	pr := p.in(dir)
	if err := p.Bind(ctx, tm.ID, pr); err != nil {
		p.w.t.Fatalf("%s binding: %v", p.name, err)
	}
	return pr
}

func (p person) adds(pr project.Project, title, body string) memory.Memory {
	p.w.t.Helper()
	r, err := p.mem.Add(ctx, memory.Draft{ProjectID: pr.ID, Title: title, Body: body}, memory.AddMode{ForceNew: true})
	if err != nil {
		p.w.t.Fatal(err)
	}
	return r.Memory
}

func (p person) shares(pr project.Project, title string) memory.Memory {
	p.w.t.Helper()
	m := p.adds(pr, title, "")
	if _, err := p.Share(ctx, m.ID, pr.ID, pr.Root, false); err != nil {
		p.w.t.Fatal(err)
	}
	p.syncs()
	return m
}

func (p person) syncs() Report {
	p.w.t.Helper()
	p.wakes()
	r, err := p.Sync(ctx)
	if err != nil {
		p.w.t.Fatalf("%s syncing: %v", p.name, err)
	}
	return r
}

// wakes forgets that a server didn't answer.
func (p person) wakes() {
	p.db.Tx(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, `UPDATE team SET down_till = 0`); return err })
}

// titles is everything this person has, in order.
func (p person) titles() string {
	p.w.t.Helper()
	all, err := p.mem.List(ctx, memory.Filter{})
	if err != nil {
		p.w.t.Fatal(err)
	}
	var out []string
	for _, m := range all {
		out = append(out, m.Title)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (p person) want(titles string) {
	p.w.t.Helper()
	if got := p.titles(); got != titles {
		p.w.t.Errorf("%s has %q, want %q", p.name, got, titles)
	}
}

func (p person) get(id string) memory.Memory {
	p.w.t.Helper()
	m, err := p.mem.Get(ctx, id)
	if err != nil {
		p.w.t.Fatalf("%s: %v", p.name, err)
	}
	return m
}
