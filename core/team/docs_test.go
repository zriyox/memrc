package team

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/commit"
	"github.com/zriyox/memrc/internal/teamapi"
)

func TestDocuments(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	r, _ := ann.Of(ctx, ann.in(a).ID)
	d, err := ann.SaveDoc(ctx, Doc{Title: "How to release", Body: "Run it.", Repo: r}, a, "")
	if err != nil || d.Rev != 1 || d.Who != "ann" {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := ann.SaveDoc(ctx, Doc{Title: "Prices", Body: "total() in src/price.go", Map: true, Repo: r}, a, "codex"); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	all, err := bob.Docs(ctx, rb)
	if err != nil || len(all) != 2 || all[0].Title != "How to release" || !all[1].Map {
		t.Fatalf("%+v %v", all, err)
	}
	if st := bob.Label(ctx, all[1], b); st != commit.Fresh {
		t.Errorf("%q", st)
	}
	os.WriteFile(filepath.Join(b, "src", "price.go"), []byte("package changed"), 0o600)
	if st := bob.Label(ctx, all[1], b); st != commit.Stale {
		t.Errorf("%q", st)
	}
	theirs := all[0]
	theirs.Body = "Run it twice."
	if _, err := bob.SaveDoc(ctx, theirs, b, ""); err != nil {
		t.Fatal(err)
	}
	d.Body = "Don't."
	if _, err := ann.SaveDoc(ctx, d, a, ""); !teamapi.Is(err, "changed") {
		t.Errorf("bob was faster: %v", err)
	}
	ann.syncs()
	now, _ := ann.Doc(ctx, d.ID)
	if now.Body != "Run it twice." || now.Who != "bob" {
		t.Errorf("%+v", now)
	}
	if err := ann.RemoveDoc(ctx, now); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	if _, err := bob.Doc(ctx, d.ID); !errors.Is(err, ErrNoDoc) {
		t.Errorf("%v", err)
	}
}

func TestDocLabelsAtOnce(t *testing.T) {
	w, _, _, bob, _, b := pair(t)
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	save := func(title string, isMap bool) Doc {
		t.Helper()
		d, err := bob.SaveDoc(ctx, Doc{Title: title, Body: "src/price.go", Map: isMap, Repo: rb}, b, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	stale := save("before the change", true)
	plain := save("not about code", false)
	if err := os.WriteFile(filepath.Join(b, "src", "price.go"), []byte("package changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.git(b, "commit", "-qam", "change the price")
	fresh := save("after the change", true)
	if err := os.WriteFile(filepath.Join(b, "src", "price.go"), []byte("package never committed"), 0o600); err != nil {
		t.Fatal(err)
	}
	absent := save("only in my working tree", true)
	w.git(b, "checkout", "-q", "--", ".")
	all, err := bob.Docs(ctx, rb)
	if err != nil {
		t.Fatal(err)
	}
	got := bob.DocLabels(ctx, all, b)
	for id, want := range map[string]commit.State{
		stale.ID:  commit.Stale,
		fresh.ID:  commit.Fresh,
		absent.ID: commit.Absent,
		plain.ID:  "",
	} {
		if got[id] != want {
			t.Errorf("%s: got %q, want %q", id, got[id], want)
		}
	}
}

func TestPagesWrittenOffline(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	r, _ := ann.Of(ctx, ann.in(a).ID)
	for _, body := range []string{"src/price.go, first", "src/price.go, second"} {
		if err := ann.Write(ctx, r, Page{Title: "Prices", Body: body, Map: true, Agent: "codex"}, a); err != nil {
			t.Fatal(err)
		}
	}
	if all, _ := ann.Docs(ctx, r); len(all) != 1 || all[0].Body != "src/price.go, second" {
		t.Fatalf("%+v", all)
	}
	ann.syncs()
	bob.syncs()
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	if err := bob.Write(ctx, rb, Page{Title: "prices", Body: "src/price.go, bob's", Map: true}, b); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	ann.syncs()
	all, _ := ann.Docs(ctx, r)
	if len(all) != 1 || all[0].Body != "src/price.go, bob's" || all[0].Who != "bob" || ann.Label(ctx, all[0], a) != commit.Fresh {
		t.Errorf("%+v", all)
	}
}

func TestPagesThatStayHere(t *testing.T) {
	_, _, ann, _, a, _ := pair(t)
	r, _ := ann.Of(ctx, ann.in(a).ID)
	// A path on this computer is no reason: see TestWhatHasPathsInItIsSharedAllTheSame.
	for _, p := range []Page{{Body: "no title"}, {Title: "No text"}} {
		if err := ann.Write(ctx, r, p, a); err == nil {
			t.Errorf("%+v", p)
		}
	}
	if all, _ := ann.Docs(ctx, r); len(all) != 0 {
		t.Errorf("%+v", all)
	}
}

func TestAPageSomeoneElseChangedFirstIsNotLost(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	r, _ := ann.Of(ctx, ann.in(a).ID)
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	if err := ann.Write(ctx, r, Page{Title: "Deploy", Body: "the first way"}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	// Both write it again before either hears of the other.
	if err := bob.Write(ctx, rb, Page{Title: "Deploy", Body: "bob's way, written offline"}, b); err != nil {
		t.Fatal(err)
	}
	if err := ann.Write(ctx, r, Page{Title: "Deploy", Body: "ann's way"}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	bob.syncs()
	ann.syncs()
	for who, p := range map[string]person{"ann": ann, "bob": bob} {
		rp := r
		if who == "bob" {
			rp = rb
		}
		all, err := p.Docs(ctx, rp)
		if err != nil {
			t.Fatal(err)
		}
		said := map[string]string{}
		for _, d := range all {
			said[d.Body] = d.Title
		}
		if said["ann's way"] != "Deploy" {
			t.Errorf("%s: the page should say what was saved first: %v", who, said)
		}
		if kept := said["bob's way, written offline"]; kept == "" || kept == "Deploy" {
			t.Errorf("%s: what bob wrote should be kept beside it: %v", who, said)
		}
	}
}

func TestACopyKeptBesideCanStillBeChanged(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	r, _ := ann.Of(ctx, ann.in(a).ID)
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	long := strings.Repeat("部署", 40) // as long as a title may be
	if err := ann.Write(ctx, r, Page{Title: long, Body: "the first way"}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	if err := bob.Write(ctx, rb, Page{Title: long, Body: "bob's way"}, b); err != nil {
		t.Fatal(err)
	}
	if err := ann.Write(ctx, r, Page{Title: long, Body: "ann's way"}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	all, _ := bob.Docs(ctx, rb)
	for _, d := range all {
		if d.Body != "bob's way" {
			continue
		}
		if d.Title == long {
			t.Fatal("it wasn't kept beside")
		}
		if err := bob.Write(ctx, rb, Page{Title: d.Title, Body: "bob's way, tidied"}, b); err != nil {
			t.Fatalf("a title of %d letters can't be saved again: %v", utf8.RuneCountInString(d.Title), err)
		}
		return
	}
	t.Fatalf("what bob wrote is gone: %v", all)
}

func TestTwoWhoWroteTheSameDontGetTwoPages(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	r, _ := ann.Of(ctx, ann.in(a).ID)
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	if err := ann.Write(ctx, r, Page{Title: "Deploy", Body: "the first way"}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	// The same words from both, as when a save arrived and its answer didn't.
	for _, w := range []struct {
		p    person
		r    Repo
		root string
	}{{bob, rb, b}, {ann, r, a}} {
		if err := w.p.Write(ctx, w.r, Page{Title: "Deploy", Body: "the new way"}, w.root); err != nil {
			t.Fatal(err)
		}
	}
	ann.syncs()
	bob.syncs()
	bob.syncs()
	all, _ := bob.Docs(ctx, rb)
	if len(all) != 1 || all[0].Body != "the new way" {
		t.Fatalf("one page that says the new way, not %v", all)
	}
}
