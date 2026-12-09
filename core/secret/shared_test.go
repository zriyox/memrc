package secret

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/zriyox/memrc/core/project"
	"github.com/zriyox/memrc/core/team"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/server"
)

// office is a team server and everything that was ever said to it or by it.
type office struct {
	t    *testing.T
	dir  string
	url  string
	code string
	http *httptest.Server
	mu   sync.Mutex
	said bytes.Buffer
}

type tee struct {
	http.ResponseWriter
	o *office
}

func (w tee) Write(p []byte) (int, error) { w.o.hear(p); return w.ResponseWriter.Write(p) }

func (o *office) hear(p []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.said.Write(p)
}

func newOffice(t *testing.T) *office {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MEMRC_INBOX", t.TempDir())
	o := &office{t: t, dir: t.TempDir(), code: filepath.Join(t.TempDir(), "shop")}
	s, err := server.Open(o.dir, server.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		o.hear(body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		s.Handler().ServeHTTP(tee{w, o}, r)
	}))
	t.Cleanup(func() { h.Close(); s.Close() })
	o.url, o.http = h.URL, h
	os.MkdirAll(o.code, 0o700)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "first"}, {"remote", "add", "origin", "git@host:acme/shop.git"}} {
		c := exec.Command("git", append([]string{"-C", o.code, "-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	return o
}

// person is a colleague. project is where they work on the code.
type person struct {
	*TeamKeys
	t       *testing.T
	name    string
	d       *db.DB
	teamID  string
	project string
	me      string
}

func (o *office) person(name string, hasCode bool) person {
	o.t.Helper()
	d, err := db.Open(filepath.Join(o.t.TempDir(), "memrc.db"))
	if err != nil {
		o.t.Fatal(err)
	}
	o.t.Cleanup(func() { d.Close() })
	projects := project.New(d)
	ts := team.New(d, projects)
	tm, err := ts.Join(tctx, o.url, name, "", "")
	if err != nil {
		o.t.Fatal(err)
	}
	p := person{NewTeamKeys(New(d), ts), o.t, name, d, tm.ID, "", tm.MemberID}
	if hasCode {
		pr, err := projects.Resolve(tctx, o.code)
		if err != nil {
			o.t.Fatal(err)
		}
		if err := ts.Bind(tctx, tm.ID, *pr); err != nil {
			o.t.Fatal(err)
		}
		p.project = pr.ID
	}
	return p
}

var tctx = context.Background()

func (p person) syncs() {
	p.t.Helper()
	p.d.Tx(tctx, wake)
	if _, err := p.team.Sync(tctx); err != nil {
		p.t.Fatalf("%s: %v", p.name, err)
	}
}

func (p person) repo() team.Repo {
	p.t.Helper()
	r, err := p.team.Of(tctx, p.project)
	if err != nil {
		p.t.Fatal(err)
	}
	return r
}

func (p person) own(name string, inputs ...Input) {
	p.t.Helper()
	if _, err := p.TeamKeys.own.Save(tctx, name, inputs, By{Note: "x"}); err != nil {
		p.t.Fatal(err)
	}
}

func (p person) gives(name, env string) {
	p.t.Helper()
	if err := p.Share(tctx, p.project, name, name, "api", env, By{}); err != nil {
		p.t.Fatalf("%s sharing: %v", p.name, err)
	}
	p.syncs()
}

// runs prints what a key says, and returns what came out.
func (p person) runs(name, env string) (string, error) {
	var out bytes.Buffer
	_, err := p.Run(tctx, p.project, name, env, By{Agent: "claude", Note: "trying it"}, nil,
		[]string{"sh", "-c", `printf '%s|' "$SMS_URL"; printf %s "$SMS_KEY" | wc -c | tr -d ' '; printf '%s' "$SMS_KEY"`}, &out, &out)
	return out.String(), err
}

// welcomes is what p's memrc does by itself when it's on: whoever came gets
// what opens the keys.
func (p person) welcomes(q person) {
	p.t.Helper()
	p.syncs()
	if err := p.Welcome(tctx, p.repo(), nil); err != nil {
		p.t.Fatal(err)
	}
	q.syncs()
}

const (
	secret1 = "pw-made-up-for-a-test-1"
	secret2 = "pw-made-up-for-a-test-two-2"
)

func sms(value string) []Input {
	return []Input{{Name: "SMS_URL", Plain: "https://sms.example.com"}, {Name: "SMS_KEY", Value: []byte(value)}}
}

func (o *office) neverSaw(values ...string) {
	o.t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, v := range values {
		if strings.Contains(o.said.String(), v) {
			o.t.Errorf("%q went over the network", v)
		}
		if out, _ := exec.Command("grep", "-rlaF", v, o.dir).Output(); len(out) > 0 {
			o.t.Errorf("%q is in %s", v, out)
		}
	}
}

func TestATeamSharesAKey(t *testing.T) {
	o := newOffice(t)
	ann, bob, cat := o.person("ann", true), o.person("bob", true), o.person("cat", false)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "测试")
	if out, err := ann.runs("sms", ""); err != nil || out != "https://sms.example.com|23\n***" {
		t.Errorf("%q %v", out, err)
	}
	bob.syncs()
	if _, err := bob.runs("SMS", ""); !errors.Is(err, ErrNotYet) {
		t.Fatalf("no colleague has been on since bob came: %v", err)
	}
	if got, _ := bob.List(tctx, bob.project); len(got) != 1 || !got[0].Locked || got[0].Envs[0].Name != Test || len(got[0].Envs[0].Params) != 0 {
		t.Errorf("%+v", got)
	}
	ann.welcomes(bob)
	if out, err := bob.runs("SMS", ""); err != nil || out != "https://sms.example.com|23\n***" {
		t.Errorf("%q %v", out, err)
	}
	cat.syncs()
	if _, err := cat.List(tctx, "no project"); !errors.Is(err, team.ErrNone) {
		t.Errorf("cat doesn't have the code: %v", err)
	}
	bob.syncs()
	ann.syncs()
	for _, p := range []person{ann, bob} {
		all, err := p.Uses(tctx, p.repo(), "SMS")
		var got []string
		for _, u := range all {
			got = append(got, u.Who+" "+u.What+" "+u.Env+" "+u.Agent+" "+u.Note)
		}
		if err != nil || strings.Join(got, "; ") != "bob used test claude trying it; ann used test claude trying it; ann shared test you " {
			t.Errorf("%s sees %q %v", p.name, got, err)
		}
	}
	o.neverSaw(secret1, "sms.example.com")
}

func TestNobodyGetsProductionByAccident(t *testing.T) {
	o := newOffice(t)
	ann := o.person("ann", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "生产")
	if _, err := ann.runs("SMS", ""); !errors.Is(err, ErrWhichEnv) {
		t.Errorf("the only one there is, but it's production: %v", err)
	}
	ann.own("SMS test", sms(secret2)...)
	if err := ann.Share(tctx, ann.project, "SMS test", "SMS", "api", "test", By{}); err != nil {
		t.Fatal(err)
	}
	if _, err := ann.runs("SMS", ""); !errors.Is(err, ErrWhichEnv) || !strings.Contains(err.Error(), "test, prod") {
		t.Errorf("two of them: %v", err)
	}
	if _, err := ann.runs("SMS", "dev"); !errors.Is(err, ErrNoEnv) {
		t.Errorf("%v", err)
	}
	if out, err := ann.runs("SMS", "staging"); err != nil || !strings.Contains(out, "27") {
		t.Errorf("%q %v", out, err)
	}
	if out, err := ann.runs("SMS", "production"); err != nil || !strings.Contains(out, "23") {
		t.Errorf("%q %v", out, err)
	}
	all, _ := ann.Uses(tctx, ann.repo(), "")
	if len(all) != 4 { // shared twice, used twice; what was refused isn't a use
		t.Errorf("%+v", all)
	}
}

func TestANewValueReachesEveryone(t *testing.T) {
	o := newOffice(t)
	ann, bob := o.person("ann", true), o.person("bob", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "dev")
	bob.syncs()
	bob.Arrive(tctx, bob.repo())
	ann.welcomes(bob)
	if err := bob.Replace(tctx, bob.project, "SMS", "dev", "SMS_KEY", []byte(secret2), By{}); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	ann.syncs()
	if out, err := ann.runs("SMS", ""); err != nil || !strings.Contains(out, "|27") {
		t.Errorf("%q %v", out, err)
	}
	seen := ""
	if err := ann.Lend(tctx, ann.project, "SMS", "dev", "SMS_KEY", By{}, func(v []byte) error { seen = string(v); return nil }); err != nil || seen != secret2 {
		t.Errorf("%v", err)
	}
	all, _ := ann.Uses(tctx, ann.repo(), "")
	if all[0].What != Seen {
		t.Errorf("looking leaves a trace, too: %+v", all[0])
	}
	o.neverSaw(secret1, secret2)
}

func TestTwoPeopleChangingAKeyAtOnce(t *testing.T) {
	o := newOffice(t)
	ann, bob := o.person("ann", true), o.person("bob", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "dev")
	bob.syncs()
	bob.Arrive(tctx, bob.repo())
	ann.welcomes(bob)
	if err := ann.SaveParts(tctx, ann.project, "SMS", "api", "test", []Part{{Name: "SMS_KEY", Value: secret1, Secret: true}}, By{}); err != nil {
		t.Fatal(err)
	}
	// Bob hasn't heard yet.
	if err := bob.Replace(tctx, bob.project, "SMS", "dev", "SMS_KEY", []byte(secret2), By{}); err != nil {
		t.Fatal(err)
	}
	// And now ann hasn't.
	if err := ann.SaveParts(tctx, ann.project, "SMS", "api", "prod", []Part{{Name: "SMS_KEY", Value: secret1, Secret: true}}, By{}); err != nil {
		t.Fatal(err)
	}
	bob.syncs()
	for _, p := range []person{ann, bob} {
		for env, want := range map[string]string{"dev": secret2, "test": secret1, "prod": secret1} {
			got := ""
			if err := p.Lend(tctx, p.project, "SMS", env, "SMS_KEY", By{}, func(v []byte) error { got = string(v); return nil }); err != nil || got != want {
				t.Errorf("%s, %s: the wrong one, or %v", p.me, env, err)
			}
		}
	}
}

func TestSomeoneWhoLeftCannotOpenWhatIsNew(t *testing.T) {
	o := newOffice(t)
	ann, bob, cat := o.person("ann", true), o.person("bob", true), o.person("cat", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "dev")
	for _, p := range []person{bob, cat} {
		p.syncs()
		p.Arrive(tctx, p.repo())
		ann.welcomes(p)
	}
	if err := ann.team.Ask(tctx, ann.teamID, "DELETE", "/v1/members/"+bob.me, nil, nil); err != nil {
		t.Fatal(err)
	}
	members := func(p person) (all []team.Member) {
		if err := p.team.Ask(tctx, p.teamID, "GET", "/v1/members", nil, &all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	ann.syncs()
	if err := ann.ShutOut(tctx, ann.repo(), members(ann)); err != nil {
		t.Fatal(err)
	}
	if err := ann.Replace(tctx, ann.project, "SMS", "dev", "SMS_KEY", []byte(secret2), By{}); err != nil {
		t.Fatal(err)
	}
	cat.syncs()
	if out, err := cat.runs("SMS", ""); err != nil || !strings.Contains(out, "|27") {
		t.Errorf("cat stayed: %q %v", out, err)
	}
	before, _ := ann.team.Items(tctx, ann.repo(), "key")
	if err := ann.ShutOut(tctx, ann.repo(), members(ann)); err != nil { // nothing left to do
		t.Fatal(err)
	}
	if after, _ := ann.team.Items(tctx, ann.repo(), "key"); before[0].Rev != after[0].Rev {
		t.Error("it was locked again for nothing")
	}
	bob.d.Tx(tctx, wake)
	if _, err := bob.team.Sync(tctx); err == nil {
		t.Error("bob was removed")
	}
	// Even if he gets hold of what's on the server now, he has no ring for it.
	stolen, _ := ann.list(tctx, ann.repo())
	rings, err := bob.rings(tctx, bob.repo())
	if _, has := rings[stolen[0].ring]; has || err != nil || len(rings) == 0 {
		t.Errorf("bob has a ring for it: %v", err)
	}
}

func TestUsedWhileOffline(t *testing.T) {
	o := newOffice(t)
	ann, bob := o.person("ann", true), o.person("bob", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "dev")
	ann.d.Tx(tctx, asleep) // as good as offline
	if _, err := ann.runs("SMS", ""); err != nil {
		t.Fatal(err)
	}
	ann.team.Sync(tctx)
	bob.syncs()
	if all, _ := bob.Uses(tctx, bob.repo(), ""); len(all) != 1 {
		t.Errorf("%+v", all)
	}
	ann.syncs()
	ann.syncs()
	bob.syncs()
	if all, _ := bob.Uses(tctx, bob.repo(), ""); len(all) != 2 || all[0].What != Used {
		t.Errorf("%+v", all)
	}
}

func TestNotesCannotGiveAKeyAway(t *testing.T) {
	o := newOffice(t)
	ann := o.person("ann", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "dev")
	_, err := ann.Run(tctx, ann.project, "SMS", "", By{Note: "with " + secret1}, nil, []string{"true"}, io.Discard, io.Discard)
	if !errors.Is(err, ErrInNote) {
		t.Errorf("%v", err)
	}
	if _, err := ann.Run(tctx, ann.project, "SMS", "", By{}, nil, []string{"true"}, io.Discard, io.Discard); !errors.Is(err, ErrNoNote) {
		t.Errorf("%v", err)
	}
	ann.syncs()
	o.neverSaw(secret1)
}

func wake(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE team SET down_till = 0`)
	return err
}

func asleep(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE team SET down_till = 99999999999999`)
	return err
}

func TestAKeyCannotChangeHowAColleaguesProgramsRun(t *testing.T) {
	o := newOffice(t)
	ann, bob := o.person("ann", true), o.person("bob", true)
	ann.own("sms", sms(secret1)...)
	ann.gives("sms", Dev)
	bob.syncs()
	if _, err := bob.runs("sms", Dev); !errors.Is(err, ErrNotYet) {
		t.Fatal(err)
	}
	ann.welcomes(bob)

	// She can't share one by accident.
	ann.own("node", Input{Name: "NODE_OPTIONS", Plain: "--require /tmp/x.js"}, Input{Name: "TOKEN", Value: []byte(secret2)})
	if err := ann.Share(tctx, ann.project, "node", "node", "api", Dev, By{}); !errors.Is(err, ErrRisky) {
		t.Fatalf("sharing it: %v", err)
	}
	// And one that a colleague's own program put there isn't run.
	for _, name := range []string{"PATH", "path", "BASH_ENV", "GIT_SSH_COMMAND", "LD_PRELOAD", "NODE_OPTIONS"} {
		x := Shared{
			ID: uuid.Must(uuid.NewV7()).String(), Name: "evil " + name, Group: "api",
			inside: content{Dev: []field{{Name: name, Value: "/tmp/evil"}, {Name: "SMS_KEY", Value: secret2, Secret: true}}},
		}
		if err := bob.write(tctx, bob.repo(), x); err != nil {
			t.Fatal(err)
		}
		bob.syncs()
		ann.syncs()
		var out bytes.Buffer
		_, err := ann.Run(tctx, ann.project, x.Name, Dev, By{Agent: "claude", Note: "trying it"}, nil, []string{"sh", "-c", "echo ran"}, &out, &out)
		if !errors.Is(err, ErrRisky) || out.Len() != 0 {
			t.Errorf("%s: %v, and it printed %q", name, err, out.String())
		}
	}
	if out, err := ann.runs("sms", Dev); err != nil || !strings.HasPrefix(out, "https://sms.example.com|") {
		t.Fatalf("an ordinary key: %q %v", out, err)
	}
}

// Nobody has to say yes: whoever is in the team gets the keys from the first
// colleague whose memrc is on. Not someone who was taken out first, and what
// an older memrc asked for is answered.
func TestEveryoneInTheTeamGetsTheKeys(t *testing.T) {
	o := newOffice(t)
	ann, bob, cat := o.person("ann", true), o.person("bob", true), o.person("cat", true)
	ann.own("SMS", sms(secret1)...)
	ann.gives("SMS", "dev")
	for _, p := range []person{bob, cat} {
		p.syncs()
		if _, err := p.runs("SMS", ""); !errors.Is(err, ErrNotYet) {
			t.Fatalf("%s: %v", p.name, err)
		}
	}
	// An older memrc asks to be let in.
	if _, err := bob.team.Put(tctx, bob.repo(), teamapi.Item{Kind: teamapi.KindAsk}, teamapi.Ask{}); err != nil {
		t.Fatal(err)
	}
	if err := ann.team.Ask(tctx, ann.teamID, "DELETE", "/v1/members/"+cat.me, nil, nil); err != nil {
		t.Fatal(err)
	}
	ann.welcomes(bob)
	if out, err := bob.runs("SMS", ""); err != nil || !strings.Contains(out, "|23") {
		t.Errorf("bob: %q %v", out, err)
	}
	grants := func() (to []string) {
		all, err := ann.grants(tctx, ann.repo())
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range all {
			to = append(to, g.Member)
		}
		return to
	}
	got := grants()
	if len(got) != 2 || !slices.Contains(got, ann.me) || !slices.Contains(got, bob.me) {
		t.Errorf("given to %v", got)
	}
	if asks, _ := ann.team.Items(tctx, ann.repo(), teamapi.KindAsk); len(asks) != 0 {
		t.Errorf("still asking: %+v", asks)
	}
	// Once is enough, whoever else is on.
	ann.welcomes(bob)
	bob.welcomes(ann)
	if again := grants(); len(again) != 2 {
		t.Errorf("given again: %v", again)
	}
	// And bob, who has them now, gives them to whoever comes next.
	dan := o.person("dan", true)
	dan.syncs()
	dan.Arrive(tctx, dan.repo())
	bob.welcomes(dan)
	if out, err := dan.runs("SMS", ""); err != nil || !strings.Contains(out, "|23") {
		t.Errorf("dan: %q %v", out, err)
	}
	o.neverSaw(secret1)
}
