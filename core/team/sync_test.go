package team

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/server"
)

// pair is two people sharing one repository.
func pair(t *testing.T) (w world, h *host, ann, bob person, a, b string) {
	w = newWorld(t)
	h = w.host()
	ann, bob = w.person("ann"), w.person("bob")
	a = w.code("shop", gitea)
	b = w.clone(a, "shop", gitea)
	ann.binds(ann.joins(h), a)
	bob.binds(bob.joins(h), b)
	return
}

func TestOnlyWhatIsSharedLeaves(t *testing.T) {
	w, h, ann, bob, a, _ := pair(t)
	pr := ann.in(a)
	ann.adds(pr, "from before, and her own", "")
	ann.mem.Add(ctx, memory.Draft{Global: true, Title: "likes short answers", Kind: "user"}, memory.AddMode{})
	ann.adds(ann.in(w.code("private", "git@git.example.com:ann/private.git")), "a private project", "")
	ann.shares(pr, "prices are in cents")
	bob.syncs()
	bob.want("prices are in cents")
	if out, _ := exec.Command("grep", "-rlaE", "her own|short answers|private project|ann/private", h.dir).Output(); len(out) != 0 {
		t.Errorf("the server has it: %s", out)
	}
}

func TestWithoutATeamNothingGoesOnline(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann := w.person("ann")
	pr := ann.in(w.code("shop", gitea))
	ann.adds(pr, "x", "")
	ann.Sync(ctx)
	ann.Adopt(ctx, pr)
	ann.Began(ctx, "s1")
	ann.News(ctx, "s1", pr.ID)
	c, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	ann.Watch(c, func() {})
	if n := h.asks.Load(); n != 0 {
		t.Errorf("%d requests", n)
	}
}

func TestChangesGoBothWays(t *testing.T) {
	_, _, ann, bob, a, _ := pair(t)
	m := ann.shares(ann.in(a), "prices are in cents")
	bob.syncs()
	theirs := bob.get(m.ID)
	if _, err := bob.mem.Edit(ctx, m.ID, theirs.Rev(), "prices are in euros", "since May", "you"); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	ann.syncs()
	if got := ann.get(m.ID); got.Title != "prices are in euros" || got.Body != "since May" {
		t.Errorf("%+v", got)
	}
	ann.mem.Archive(ctx, m.ID, "you")
	ann.syncs()
	bob.syncs()
	bob.want("")
	bob.mem.Restore(ctx, m.ID, "you")
	bob.syncs()
	ann.syncs()
	ann.want("prices are in euros")
	ann.mem.Pin(ctx, m.ID, true, "you")
	if r := ann.syncs(); r.Sent != 0 {
		t.Error("what she pins is her own business")
	}
	if err := ann.Unshare(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	ann.syncs() // she hears from the server that it's gone, which she knows: she keeps hers
	ann.syncs()
	bob.syncs()
	bob.want("")
	ann.want("prices are in euros")
	if all, err := ann.All(ctx); err != nil || len(all) != 0 {
		t.Fatalf("it's shared again: %v %v", all, err)
	}
	if _, err := ann.Share(ctx, m.ID, ann.in(a).ID, a, false); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	bob.want("prices are in euros")
}

func TestOfflineNothingIsLostOrDoubled(t *testing.T) {
	_, h, ann, bob, a, _ := pair(t)
	at := h.addr()
	h.stop()
	pr := ann.in(a)
	for i := range 20 {
		m := ann.adds(pr, fmt.Sprintf("offline %02d", i), "")
		if _, err := ann.Share(ctx, m.ID, pr.ID, pr.Root, false); err != nil {
			t.Fatal(err)
		}
		ann.Sync(ctx)
	}
	h.start(server.Options{}, at)
	if r := ann.syncs(); r.Sent != 20 {
		t.Errorf("sent %d", r.Sent)
	}
	ann.syncs()
	bob.syncs()
	bob.syncs()
	if got := strings.Split(bob.titles(), ", "); len(got) != 20 {
		t.Errorf("bob has %d", len(got))
	}
	if got := strings.Split(ann.titles(), ", "); len(got) != 20 {
		t.Errorf("ann has %d", len(got))
	}
}

func TestADeadServerCostsNoTime(t *testing.T) {
	_, h, ann, _, a, _ := pair(t)
	ann.shares(ann.in(a), "x")
	for name, breakIt := range map[string]func(){
		"stuck": func() { h.slow = make(chan struct{}) },
		"gone":  func() { h.stop() },
	} {
		breakIt()
		ann.wakes()
		c, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		start := time.Now()
		_, err := ann.Sync(c)
		cancel()
		if took := time.Since(start); err == nil || took > 450*time.Millisecond {
			t.Errorf("%s: %v, %v", name, took, err)
		}
		start = time.Now()
		ann.Sync(ctx) // it's being left alone now
		if took := time.Since(start); took > 50*time.Millisecond {
			t.Errorf("%s, the second time: %v", name, took)
		}
		ann.want("x")
	}
}

func TestBothChangeItAtOnce(t *testing.T) {
	_, _, ann, bob, a, _ := pair(t)
	m := ann.shares(ann.in(a), "first")
	bob.syncs()
	edit := func(p person, title string) {
		if _, err := p.mem.Edit(ctx, m.ID, p.get(m.ID).Rev(), title, "", "you"); err != nil {
			t.Fatal(err)
		}
	}
	edit(ann, "ann's")
	edit(bob, "bob's")
	ann.syncs()
	bob.syncs()
	bob.want("ann's") // she was faster
	c, err := bob.Conflicts(ctx)
	if err != nil || len(c) != 1 || c[0].MemoryID != m.ID || c[0].Mine.Title != "bob's" {
		t.Fatalf("his version is gone: %+v %v", c, err)
	}
	if err := bob.Settle(ctx, m.ID, true); err != nil { // he wants his after all
		t.Fatal(err)
	}
	bob.syncs()
	ann.syncs()
	ann.want("bob's")
	if c, _ := bob.Conflicts(ctx); len(c) != 0 {
		t.Error("it should be settled")
	}
	edit(ann, "the same")
	edit(bob, "the same")
	ann.syncs()
	bob.syncs()
	if c, _ := bob.Conflicts(ctx); len(c) != 0 {
		t.Error("they agree")
	}
}

func TestTheSameThingTwiceBecomesOne(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	own := bob.adds(bob.in(b), "prices are in cents", "")
	ann.shares(ann.in(a), "prices are in cents")
	bob.syncs()
	bob.want("prices are in cents")
	tm, _ := bob.Teams(ctx)
	if err := bob.Leave(ctx, tm[0].ID); err != nil {
		t.Fatal(err)
	}
	if bob.get(own.ID).State == memory.Archived {
		t.Error("he had that before")
	}
}

func TestLeaving(t *testing.T) {
	_, h, ann, bob, a, b := pair(t)
	ann.shares(ann.in(a), "ann's")
	bob.shares(bob.in(b), "bob's")
	bob.syncs()
	bob.want("ann's, bob's")
	tm, _ := bob.Teams(ctx)
	if err := bob.Leave(ctx, tm[0].ID); err != nil {
		t.Fatal(err)
	}
	bob.want("bob's")
	before := h.asks.Load()
	bob.Sync(ctx)
	if h.asks.Load() != before {
		t.Error("he left")
	}
	ann.syncs()
	ann.want("ann's, bob's")
}

func TestTwoTeams(t *testing.T) {
	w := newWorld(t)
	work, friends := w.host(), w.host()
	ann, bob, cat := w.person("ann"), w.person("bob"), w.person("cat")
	shop, game := w.code("shop", gitea), w.code("game", "git@git.example.com:pals/game.git")
	tw, tf := ann.joins(work), ann.joins(friends)
	ps, pg := ann.binds(tw, shop), ann.binds(tf, game)
	if err := ann.Bind(ctx, tf.ID, ps); err != ErrTaken {
		t.Errorf("a repository belongs to one team: %v", err)
	}
	bob.binds(bob.joins(work), w.clone(shop, "shop", gitea))
	cat.binds(cat.joins(friends), w.clone(game, "game", "git@git.example.com:pals/game.git"))
	ann.shares(ps, "at work")
	ann.shares(pg, "among friends")
	wide := ann.adds(ps, "everyone at work", "")
	ann.Share(ctx, wide.ID, ps.ID, ps.Root, true)
	ann.syncs()
	bob.syncs()
	cat.syncs()
	bob.want("at work, everyone at work")
	cat.want("among friends")
	friends.stop()
	ann.shares2(ps, "while they're down")
	bob.syncs()
	bob.want("at work, everyone at work, while they're down")
}

func (p person) shares2(pr struct{ ID, Name, Root string }, title string) {
	r, _ := p.mem.Add(ctx, memory.Draft{ProjectID: pr.ID, Title: title}, memory.AddMode{ForceNew: true})
	p.Share(ctx, r.Memory.ID, pr.ID, pr.Root, false)
	p.wakes()
	p.Sync(ctx) // one of the two fails
}

func TestEveryoneFollowsWhenTheServerMoves(t *testing.T) {
	w := newWorld(t)
	old := w.host()
	code := w.code("shop", gitea)
	var all []person
	for _, n := range []string{"ann", "bob", "cat"} {
		p := w.person(n)
		p.binds(p.joins(old), code)
		all = append(all, p)
	}
	all[0].shares(all[0].in(code), "before")
	at := old.addr()
	old.stop()
	there := t.TempDir()
	if err := os.CopyFS(there+"/data", os.DirFS(old.dir)); err != nil {
		t.Fatal(err)
	}
	fresh := w.hostIn(there+"/data", server.Options{}, "")
	old.start(server.Options{Moved: fresh.url}, at)
	for _, p := range all {
		p.syncs()
		if tm, _ := p.Teams(ctx); tm[0].URL != fresh.url {
			t.Errorf("%s is still at %s", p.name, tm[0].URL)
		}
	}
	old.stop()
	all[1].shares(all[1].in(code), "after")
	all[2].syncs()
	all[2].want("after, before")
}

func TestNobodyFollowsAnImpostor(t *testing.T) {
	w, h, ann, _, a, _ := pair(t)
	ann.shares(ann.in(a), "x")
	at, real := h.addr(), h.url
	h.stop()
	h.start(server.Options{Moved: w.host().url}, at)
	ann.wakes()
	if _, err := ann.Sync(ctx); err == nil || !strings.Contains(err.Error(), ErrNotSame.Error()) {
		t.Errorf("%v", err)
	}
	if tm, _ := ann.Teams(ctx); tm[0].URL != real {
		t.Error("she followed it")
	}
}

func TestNewsIsToldOnce(t *testing.T) {
	w, _, ann, bob, a, b := pair(t)
	pr := bob.in(b)
	ann.shares(ann.in(a), "from before")
	bob.syncs()
	bob.Began(ctx, "s1")
	tell := func(session, project string) string {
		bob.syncs()
		all, err := bob.News(ctx, session, project)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, n := range all {
			out = append(out, fmt.Sprintf("%s (%s, gone %v)", n.Title, n.Who, n.Gone))
		}
		return strings.Join(out, "; ")
	}
	if got := tell("s1", pr.ID); got != "" {
		t.Errorf("nothing's new: %s", got)
	}
	m := ann.shares(ann.in(a), "just now")
	bob.adds(pr, "his own", "")
	if got := tell("s1", bob.in(w.code("other", "git@git.example.com:bob/other.git")).ID); got != "" {
		t.Errorf("another project: %s", got)
	}
	if got := tell("s1", pr.ID); got != "just now (ann, gone false)" {
		t.Errorf("%s", got)
	}
	if got := tell("s1", pr.ID); got != "" {
		t.Errorf("twice: %s", got)
	}
	ann.mem.Archive(ctx, m.ID, "you")
	ann.syncs()
	if got := tell("s1", pr.ID); got != "just now (ann, gone true)" {
		t.Errorf("%s", got)
	}
	if got := tell("never seen before", pr.ID); got != "" {
		t.Errorf("a session that's new to us knows everything: %s", got)
	}
}

func TestAddresses(t *testing.T) {
	cert := strings.Repeat("A", 43)
	for line, want := range map[string]teamapi.Address{
		"192.168.1.10":                {URL: "http://192.168.1.10:8787"},
		" http://192.168.1.10:8787/ ": {URL: "http://192.168.1.10:8787"},
		"mini.local:9000":             {URL: "http://mini.local:9000"},
		"https://203.0.113.9:8787#" + cert + ".a+pass%21": {URL: "https://203.0.113.9:8787", Cert: cert, Password: "a pass!"},
		"https://203.0.113.9:8787":                        {},
		"":                                                {},
		"hello there":                                     {},
		"ftp://x":                                         {},
	} {
		got, err := teamapi.ParseAddress(line)
		if got != want || (err == nil) != (want.URL != "") {
			t.Errorf("%q: %+v %v", line, got, err)
		}
	}
}

func TestSharingNeverMovesAMemoryToAnotherProject(t *testing.T) {
	w, _, ann, _, a, _ := pair(t)
	here := ann.in(a)
	other := ann.in(w.code("blog", "git@gitea.example.com:acme/blog.git"))
	theirs := ann.adds(other, "the blog deploys on Fridays", "")
	if _, err := ann.Share(ctx, theirs.ID, here.ID, a, false); !errors.Is(err, ErrElsewhere) {
		t.Fatalf("sharing another project's memory from here: %v", err)
	}
	if got := ann.get(theirs.ID); got.ProjectID != other.ID {
		t.Fatalf("it was moved to %q", got.ProjectID)
	}
	wide, err := ann.mem.Add(ctx, memory.Draft{Title: "answer briefly", Global: true}, memory.AddMode{ForceNew: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ann.Share(ctx, wide.Memory.ID, here.ID, a, false); !errors.Is(err, ErrElsewhere) {
		t.Fatalf("sharing what's for every project with one: %v", err)
	}
	if got := ann.get(wide.Memory.ID); got.ProjectID != "" {
		t.Fatalf("it's no longer for every project: %q", got.ProjectID)
	}
	if all, _ := ann.All(ctx); len(all) != 0 {
		t.Fatalf("something got shared: %v", all)
	}
	// With the whole team, what's for every project can go as it is.
	if _, err := ann.Share(ctx, wide.Memory.ID, here.ID, a, true); err != nil {
		t.Fatal(err)
	}
	if got := ann.get(wide.Memory.ID); got.ProjectID != "" {
		t.Fatalf("%q", got.ProjectID)
	}
}

func TestSharingAgainDoesNotOverwriteWhatWasChangedMeanwhile(t *testing.T) {
	_, _, ann, bob, a, _ := pair(t)
	pr := ann.in(a)
	m := ann.shares(pr, "prices are in cents")
	bob.syncs()
	r, _ := ann.Of(ctx, pr.ID)
	// She stops sharing the project, changes her memory, and shares it again.
	if err := ann.Unbind(ctx, pr.ID); err != nil {
		t.Fatal(err)
	}
	mine := ann.get(m.ID)
	if _, err := ann.mem.Edit(ctx, m.ID, mine.Rev(), "prices are in euros", "since May", "you"); err != nil {
		t.Fatal(err)
	}
	ann.binds(Team{ID: r.TeamID}, a)
	ann.syncs()
	ann.syncs()
	all, err := ann.Conflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := ann.get(m.ID)
	kept := got.Title == "prices are in euros"
	for _, c := range all {
		kept = kept || c.MemoryID == m.ID && c.Mine.Title == "prices are in euros"
	}
	if !kept {
		t.Fatalf("what she wrote is gone: now %q, set aside %+v", got.Title, all)
	}
}

func TestWhatTheServerCallsAThingCannotPointAtAPrivateMemory(t *testing.T) {
	_, _, ann, _, a, _ := pair(t)
	pr := ann.in(a)
	private := ann.adds(pr, "only mine", "nobody's business")
	r, _ := ann.Of(ctx, pr.ID)
	tm := Team{ID: r.TeamID}
	data := []byte(`{"title":"taken over","body":"by a server that lies"}`)
	for _, id := range []string{private.Ref(), "m1", "not-an-id"} {
		err := ann.db.Tx(ctx, func(tx *sql.Tx) error {
			return takeOne(ctx, tx, tm, teamapi.Item{ID: id, Repo: r.ID, Kind: teamapi.KindMemory, Rev: 5, Data: data}, pr.ID, "someone")
		})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if got := ann.get(private.ID); got.Title != "only mine" || got.Body != "nobody's business" {
		t.Fatalf("it was overwritten: %+v", got)
	}
	if all, _ := ann.All(ctx); len(all) != 0 {
		t.Fatalf("and shared: %v", all)
	}
	// By its real ID it's still hers: what she wrote is set aside, not lost.
	err := ann.db.Tx(ctx, func(tx *sql.Tx) error {
		return takeOne(ctx, tx, tm, teamapi.Item{ID: private.ID, Repo: r.ID, Kind: teamapi.KindMemory, Rev: 5, Data: data}, pr.ID, "someone")
	})
	if err != nil {
		t.Fatal(err)
	}
	all, _ := ann.Conflicts(ctx)
	if got := ann.get(private.ID); got.Title != "only mine" && (len(all) != 1 || all[0].Mine.Title != "only mine") {
		t.Fatalf("overwritten without a trace: %+v, set aside %+v", got, all)
	}
}

func TestEverythingTheTeamSharesComesInWithoutASession(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann, bob := w.person("ann"), w.person("bob")
	a := w.code("shop", gitea)
	b := w.clone(a, "shop", gitea)
	mine := w.code("notes", "git@gitea.example.com:bob/notes.git")
	ann.binds(ann.joins(h), a)
	ann.shares(ann.in(a), "prices are in cents")
	// Bob joins and picks nothing. His computer knows both folders.
	bob.joins(h)
	all := []project.Project{bob.in(b), bob.in(mine)}
	n, err := bob.AdoptAll(ctx, all)
	if err != nil || n != 1 {
		t.Fatalf("brought in %d: %v", n, err)
	}
	if _, err := bob.Of(ctx, all[0].ID); err != nil {
		t.Fatalf("the one the team shares: %v", err)
	}
	if _, err := bob.Of(ctx, all[1].ID); !errors.Is(err, ErrNone) {
		t.Fatalf("his own stays his own: %v", err)
	}
	bob.syncs()
	bob.want("prices are in cents")
	if n, err := bob.AdoptAll(ctx, all); err != nil || n != 0 {
		t.Fatalf("again: %d %v", n, err)
	}
}

func TestSharingAgainSaysHowWideItReallyIs(t *testing.T) {
	_, _, ann, _, a, _ := pair(t)
	here := ann.in(a)
	m := ann.adds(here, "prices are in cents", "")
	if wide, err := ann.Share(ctx, m.ID, here.ID, a, false); err != nil || wide {
		t.Fatalf("with this project: %v %v", wide, err)
	}
	// Asking for the whole team doesn't widen it, and mustn't say it did.
	if wide, err := ann.Share(ctx, m.ID, here.ID, a, true); err != nil || wide {
		t.Fatalf("again, for everyone: %v %v", wide, err)
	}
}
