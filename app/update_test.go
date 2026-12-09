package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/zriyox/memrc/internal/update"
)

// A build that was never released doesn't look for one by itself: it would
// offer to replace what someone is trying out. Asked, it looks.
func TestOnlyAReleaseLooksForTheNextByItself(t *testing.T) {
	t.Setenv("MEMRC_HOME", t.TempDir())
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		pack := update.Package()
		fmt.Fprintf(w, `{"tag_name":"v9.0.0","body":"new","assets":[{"name":%q,"browser_download_url":"x"},{"name":%q,"browser_download_url":"x"}]}`, pack, pack+".sig")
	}))
	defer srv.Close()
	was, wasVersion := releases, version
	defer func() { releases, version = was, wasVersion }()
	releases = update.Source{API: srv.URL}

	version = unreleased
	a := &API{}
	if v, err := a.CheckUpdate(false); err != nil || v.Latest != "" || asked.Load() != 0 {
		t.Errorf("by itself: %+v %v, asked %d", v, err, asked.Load())
	}
	if v, err := a.CheckUpdate(true); err != nil || v.Latest != "9.0.0" || asked.Load() != 1 {
		t.Errorf("asked: %+v %v, asked %d", v, err, asked.Load())
	}

	version = "0.2.3"
	b := &API{}
	t.Setenv("MEMRC_HOME", t.TempDir())
	if v, err := b.CheckUpdate(false); err != nil || v.Latest != "9.0.0" || asked.Load() != 2 {
		t.Errorf("a release: %+v %v, asked %d", v, err, asked.Load())
	}
}
