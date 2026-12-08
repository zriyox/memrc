package team

import (
	"crypto/tls"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/server"
)

// public starts a server the way --public does, and returns the line it prints.
func (w world) public(password string) (url, print string) {
	w.t.Helper()
	s, err := server.Open(w.t.TempDir(), server.Options{Public: true, Password: password})
	if err != nil {
		w.t.Fatal(err)
	}
	cert, print, err := s.Certificate()
	if err != nil {
		w.t.Fatal(err)
	}
	h := httptest.NewUnstartedServer(s.Handler())
	h.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	h.StartTLS()
	w.t.Cleanup(func() { h.CloseClientConnections(); h.Close(); s.Close() })
	return h.URL, print
}

func TestAPublicServer(t *testing.T) {
	w := newWorld(t)
	url, print := w.public("a pass!")
	_, other := w.public("a pass!")
	ann := w.person("ann")
	for name, c := range map[string]struct {
		line string
		ok   func(error) bool
	}{
		"another server's certificate": {url + "#" + other + ".a+pass%21", func(err error) bool { return errors.Is(err, teamapi.ErrCertificate) }},
		"no certificate at all":        {url, func(err error) bool { return errors.Is(err, teamapi.ErrAddress) }},
		"the wrong password":           {url + "#" + print + ".wrong", func(err error) bool { return teamapi.Is(err, "password") }},
		"no password":                  {url + "#" + print, func(err error) bool { return teamapi.Is(err, "password") }},
		"in the clear":                 {strings.Replace(url, "https", "http", 1), func(err error) bool { return err != nil }},
	} {
		if _, err := ann.Join(ctx, c.line, "ann", "", ""); !c.ok(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if all, _ := ann.Teams(ctx); len(all) != 0 {
		t.Fatal("she joined anyway")
	}
	if _, err := ann.Join(ctx, url+"#"+print+".a+pass%21", "ann", "", ""); err != nil {
		t.Fatalf("the whole line: %v", err)
	}
	code := w.code("shop", gitea)
	tm, _ := ann.Teams(ctx)
	ann.shares(ann.binds(tm[0], code), "over the internet")
}
