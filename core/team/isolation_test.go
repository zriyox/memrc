package team

import (
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/server"
)

const gitea = "http://192.168.1.10:3000/acme/shop.git"

func TestBothHaveTheCode(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann, bob := w.person("ann"), w.person("bob")
	mine := w.code("shop", gitea)
	// The same server by another name, over ssh, in another folder.
	theirs := w.clone(mine, "my-copy", "ssh://git@company-git:222/acme/shop.git")
	a := ann.binds(ann.joins(h), mine)
	b := bob.binds(bob.joins(h), theirs)
	m := ann.shares(a, "prices are in cents")
	bob.syncs()
	bob.want("prices are in cents")
	if got := bob.get(m.ID); got.ProjectID != b.ID {
		t.Error("it's in the wrong project")
	}
	all, _ := bob.All(ctx)
	if x := all[m.ID]; x.Who != "ann" || x.Mine {
		t.Errorf("%+v", x)
	}
}

func TestWithoutTheCodeThereIsNothing(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	boss, ann, bob := w.person("boss"), w.person("ann"), w.person("bob")
	boss.joins(h)
	code := w.code("shop", gitea)
	m := ann.shares(ann.binds(ann.joins(h), code), "prices are in cents")
	team := bob.joins(h)
	bob.syncs()
	bob.want("")

	// Knowing the number of the memory or the name of the repository is no help.
	try := func(id, repo, proof string) string {
		in := teamapi.Put{Item: teamapi.Item{ID: id, Repo: repo, Kind: "memory", Rev: 1, Gone: true}, Proof: proof}
		err := bob.Ask(ctx, team.ID, "PUT", "/v1/items", in, nil)
		if err == nil {
			t.Error("that worked")
			return ""
		}
		return err.Error()
	}
	r, _ := ann.Of(ctx, ann.in(code).ID)
	nothing := try(uuid.NewString(), "", "")
	if a, b, c := try(m.ID, "", ""), try(m.ID, r.ID, ""), try(m.ID, r.ID, teamapi.RepoOf("acme/shop", "").Proof); a != nothing || b != nothing || c != nothing {
		t.Errorf("he could tell it's there: %q, %q, %q instead of %q", a, b, c, nothing)
	}
	other := w.code("shop", gitea) // same name and address, other code
	bob.binds(team, other)
	bob.syncs()
	bob.want("")

	// The boss may look.
	var got teamapi.Changes
	tm, _ := boss.Teams(ctx)
	if err := boss.Ask(ctx, tm[0].ID, "POST", "/v1/sync", teamapi.Sync{At: map[string]int64{r.ID: 0}}, &got); err != nil || len(got.Items) != 1 {
		t.Errorf("%v %+v", err, got)
	}
}

func TestGettingTheCodeLaterOrDeletingIt(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann, bob := w.person("ann"), w.person("bob")
	mine := w.code("shop", gitea)
	a := ann.binds(ann.joins(h), mine)
	ann.shares(a, "prices are in cents")
	bob.joins(h)
	bob.syncs()
	bob.want("")

	theirs := w.clone(mine, "shop", gitea)
	if err := bob.Adopt(ctx, bob.in(theirs)); err != nil { // nobody has to bind it
		t.Fatal(err)
	}
	bob.syncs()
	bob.want("prices are in cents")
	bob.shares(bob.in(theirs), "his own")

	if err := os.Rename(theirs, theirs+"-gone"); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	bob.want("his own")
	if all, _ := bob.Repos(ctx); len(all) != 0 {
		t.Error("it's still shared here")
	}
	ann.syncs()
	ann.want("his own, prices are in cents") // the team keeps everything

	os.Rename(theirs+"-gone", theirs)
	bob.Adopt(ctx, bob.in(theirs))
	bob.syncs()
	bob.want("his own, prices are in cents")
}

func TestADiskThatIsNotPluggedIn(t *testing.T) {
	if deleted([]string{"/no-such-disk/code/shop"}) {
		t.Error("that's only unplugged")
	}
	d := t.TempDir()
	if !deleted([]string{d + "/shop"}) || deleted([]string{d + "/shop", d}) || deleted(nil) {
		t.Error("can't tell")
	}
}

func TestTwoFoldersWithTheSameName(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann, bob := w.person("ann"), w.person("bob")
	one, two := w.code("app", "git@git.example.com:acme/app.git"), w.code("app", "git@git.example.com:other/app.git")
	ta, tb := ann.joins(h), bob.joins(h)
	a1, a2 := ann.binds(ta, one), ann.binds(ta, two)
	bob.binds(tb, w.clone(one, "app", "git@git.example.com:acme/app.git"))
	ann.shares(a1, "about one")
	ann.shares(a2, "about two")
	bob.syncs()
	bob.want("about one")
}

func TestAForkIsAnotherRepositoryOnlyIfItsHistoryIs(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann, bob := w.person("ann"), w.person("bob")
	ann.shares(ann.binds(ann.joins(h), w.code("shop", gitea)), "prices are in cents")
	fork := w.code("shop", "git@git.example.com:bob/shop.git")
	bob.joins(h)
	bob.Adopt(ctx, bob.in(fork))
	bob.syncs()
	bob.want("")
}

func TestWhatCannotBeShared(t *testing.T) {
	w := newWorld(t)
	h := w.host()
	ann := w.person("ann")
	tm := ann.joins(h)
	if err := ann.Bind(ctx, tm.ID, ann.in(w.code("notes", ""))); !errors.Is(err, ErrNoRemote) {
		t.Errorf("a folder without a remote: %v", err)
	}
	pr := ann.binds(tm, w.code("shop", gitea))
	m := ann.adds(pr, "total() in src/price.go returns cents", "")
	wide, err := ann.Share(ctx, m.ID, pr.ID, pr.Root, true)
	if err != nil || wide {
		t.Errorf("it's about a file here, so not for every project: %v %v", wide, err)
	}
	if got := ann.get(m.ID); got.ProjectID != pr.ID {
		t.Error("it's not in the project any more")
	}
	everywhere := ann.adds(pr, "run the checks before you commit", "")
	if wide, err := ann.Share(ctx, everywhere.ID, pr.ID, pr.Root, true); err != nil || !wide || ann.get(everywhere.ID).ProjectID != "" {
		t.Errorf("%v %v", wide, err)
	}
	r, _ := ann.mem.Add(ctx, memory.Draft{ProjectID: pr.ID, Title: "likes short answers", Kind: "user"}, memory.AddMode{ForceNew: true})
	if _, err := ann.Share(ctx, r.Memory.ID, pr.ID, pr.Root, false); !errors.Is(err, ErrPersonal) {
		t.Errorf("a habit: %v", err)
	}
	path := ann.adds(pr, "logs", "in "+os.Getenv("HOME")+"/logs")
	if _, err := ann.Share(ctx, path.ID, pr.ID, pr.Root, false); err != nil {
		t.Errorf("a path on this computer is no reason to keep it: %v", err)
	}
	if _, err := ann.Share(ctx, m.ID, ann.in(w.code("private", "git@git.example.com:ann/private.git")).ID, "", false); !errors.Is(err, ErrNone) {
		t.Errorf("a project that isn't shared: %v", err)
	}
}

func TestANewPasswordShutsOutWhoeverWasNotTold(t *testing.T) {
	w := newWorld(t)
	h := w.hostIn(t.TempDir(), server.Options{Password: "old one"}, "")
	ann, bob := w.person("ann"), w.person("bob")
	code := w.code("shop", gitea)
	join := func(p person) Team {
		tm, err := p.Join(ctx, h.url, p.name, "", "old one")
		if err != nil {
			t.Fatal(err)
		}
		p.binds(tm, code)
		return tm
	}
	ta := join(ann)
	join(bob)
	at := h.addr()
	h.stop()
	h.start(server.Options{Password: "new one"}, at)
	ann.wakes()
	if _, err := ann.Sync(ctx); !teamapi.Is(err, "password") {
		t.Fatalf("ann should be asked for it: %v", err)
	}
	if err := ann.Unlock(ctx, ta.ID, "old one"); !teamapi.Is(err, "password") {
		t.Errorf("%v", err)
	}
	if err := ann.Unlock(ctx, ta.ID, "new one"); err != nil {
		t.Fatal(err)
	}
	ann.shares(ann.in(code), "since he left")
	bob.wakes()
	if _, err := bob.Sync(ctx); !teamapi.Is(err, "password") {
		t.Errorf("bob: %v", err)
	}
	bob.want("")
	// Starting it again with the same one changes nothing.
	h.stop()
	h.start(server.Options{Password: "new one"}, at)
	ann.syncs()
}
