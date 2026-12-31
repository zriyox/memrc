package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zriyox/memrc/server"
)

// office is a server, and two computers with the same code on them.
type office struct {
	url      string
	ann, bob *box
	stuck    atomic.Bool
	asked    atomic.Int64
}

func newOffice(t *testing.T) *office {
	t.Helper()
	s, err := server.Open(t.TempDir(), server.Options{})
	if err != nil {
		t.Fatal(err)
	}
	o := &office{}
	release := make(chan struct{})
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.asked.Add(1)
		if o.stuck.Load() {
			<-release
			return
		}
		s.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(func() { close(release); h.CloseClientConnections(); h.Close(); s.Close() })
	o.url = h.URL
	o.ann, o.bob = newBox(t), newBox(t)
	git := func(dir string, args ...string) {
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ann", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	os.RemoveAll(filepath.Join(o.ann.dir, ".git"))
	os.RemoveAll(o.bob.dir)
	o.ann.file("app/price.go", "package price\n")
	git(o.ann.dir, "init", "-q", "-b", "main")
	git(o.ann.dir, "add", "-A")
	git(o.ann.dir, "commit", "-qm", "first")
	git(o.ann.dir, "remote", "add", "origin", "git@host:acme/app.git")
	git(o.ann.dir, "clone", "-q", o.ann.dir, o.bob.dir)
	git(o.bob.dir, "remote", "set-url", "origin", "http://10.0.0.1:3000/acme/app.git")
	return o
}

// join puts both of them in the team. Only the first has to share the project.
func (o *office) join() {
	o.ann.ok("team", "join", o.url, "--name", "Ann")
	o.ann.ok("team", "add")
	o.bob.ok("list") // so it knows the project
	if out := o.bob.ok("team", "join", o.url, "--name", "Bob"); !strings.Contains(out, "shares acme/app") {
		o.bob.t.Fatalf("it should have noticed what they share: %s", out)
	}
}

func (b *box) says(session, words string) string {
	b.t.Helper()
	out, code, _ := b.hook(`{"cwd":"`+b.dir+`","session_id":"`+session+`","prompt":"`+words+`"}`, "prompt", "--agent", "claude")
	if code != 0 {
		b.t.Fatalf("exit %d", code)
	}
	return out
}

func (b *box) begins(session string) string {
	b.t.Helper()
	out, _, _ := b.hook(`{"cwd":"`+b.dir+`","session_id":"`+session+`"}`, "session-start", "--agent", "claude")
	return out
}

func TestATeamAtWork(t *testing.T) {
	o := newOffice(t)
	o.join()
	if out := o.bob.begins("s1"); !strings.Contains(out, "The team is connected.") {
		t.Errorf("bob's session starts with %s", out)
	}
	if out := o.bob.says("s1", "hello"); out != "" {
		t.Errorf("nothing's new: %s", out)
	}
	if out := o.ann.ok("add", "--team", "--title", "prices in price.go are in cents"); out != "saved m1, shared with colleagues on this project\n" {
		t.Errorf("%q", out)
	}
	o.ann.ok("add", "--title", "only ann's business")
	if out := o.bob.says("s1", "go on"); !strings.Contains(out, "m1 prices in price.go are in cents (Ann)") || strings.Contains(out, "business") {
		t.Errorf("bob's next message: %s", out)
	}
	if out := o.bob.says("s1", "and"); out != "" {
		t.Errorf("he was told twice: %s", out)
	}
	if out := o.bob.begins("s2"); !strings.Contains(out, `Your team, this project:\nm1 prices in price.go are in cents (Ann)\n`) {
		t.Errorf("a new session: %s", out)
	}
	if out := o.bob.says("s2", "hello"); out != "" {
		t.Errorf("it knew already: %s", out)
	}
	o.bob.file("app/price.go", "package price // in euros\n")
	if out := o.bob.ok("show", "m1"); !strings.Contains(out, "shared, by Ann") || !strings.Contains(out, "[the code has changed since") {
		t.Errorf("%s", out)
	}
	o.bob.ok("archive", "m1")
	if out := o.ann.says("s9", "hello"); out != "" { // a session nobody announced
		t.Errorf("%s", out)
	}
	if got := o.ann.list(); len(got) != 1 || got[0].Title != "only ann's business" {
		t.Errorf("%+v", got)
	}
}

func TestWhatStaysPersonal(t *testing.T) {
	o := newOffice(t)
	if out := o.ann.ok("add", "--team", "--title", "before there was a team"); !strings.HasPrefix(out, "saved m1, for the user only") {
		t.Errorf("%q", out)
	}
	if o.asked.Load() != 0 {
		t.Error("she isn't in a team, but something went online")
	}
	o.join()
	if out := o.ann.ok("add", "--team", "--kind", "user", "--title", "likes short answers"); !strings.HasPrefix(out, "saved m2, for the user only") {
		t.Errorf("%q", out)
	}
	if out := o.ann.ok("add", "--team", "--global", "--title", "total in price.go returns cents"); !strings.Contains(out, "colleagues on this project") {
		t.Errorf("it's about this project's files: %q", out)
	}
	o.ann.ok("add", "--team", "--global", "--title", "run every check before committing")
	o.bob.says("s", "x")
	var got []string
	for _, v := range o.bob.list() {
		got = append(got, v.Title)
	}
	if len(got) != 2 {
		t.Errorf("bob has %v", got)
	}
}

func TestSharingFromASandbox(t *testing.T) {
	o := newOffice(t)
	o.join()
	db := filepath.Join(o.ann.home, ".memrc", "memrc.db")
	os.Chmod(db, 0o400)
	out := o.ann.ok("add", "--team", "--title", "found in a sandbox")
	os.Chmod(db, 0o600)
	if !strings.Contains(out, "once this sandbox is done") {
		t.Fatalf("%q", out)
	}
	o.ann.says("s", "thanks")
	o.bob.begins("s1")
	if got := o.bob.list(); len(got) != 1 || got[0].Title != "found in a sandbox" {
		t.Errorf("%+v", got)
	}
}

func TestAStuckServerDoesNotHoldAnyoneUp(t *testing.T) {
	o := newOffice(t)
	o.join()
	o.ann.ok("add", "--team", "--title", "use pnpm")
	time1 := func(stdin, hook string) (string, time.Duration) {
		out, _, took := o.ann.hook(stdin, hook, "--agent", "claude")
		return out, took
	}
	in := `{"cwd":"` + o.ann.dir + `","session_id":"s","prompt":"x"}`
	usual := time.Hour
	for range 3 {
		_, took := time1(in, "session-start")
		usual = min(usual, took)
	}
	o.stuck.Store(true)
	out, took := time1(in, "session-start")
	if !strings.Contains(out, "use pnpm") || took > usual+400*time.Millisecond {
		t.Errorf("usually %v, now %v: %s", usual, took, out)
	}
	if _, took := time1(in, "prompt"); took > usual+100*time.Millisecond {
		t.Errorf("and it kept trying: %v", took)
	}
	if out := o.ann.ok("add", "--team", "--title", "saved all the same"); !strings.HasPrefix(out, "saved m2") {
		t.Errorf("%q", out)
	}

	// An unshared personal repository on Bob's machine shouldn't hit a stuck
	// team server twice (once in Adopt and again in Sync).
	side := filepath.Join(o.bob.home, "personal")
	os.MkdirAll(side, 0o755)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=Bob", "-c", "user.email=b@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "init"},
		{"remote", "add", "origin", "git@host:bob/personal.git"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", side}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	before := o.asked.Load()
	sideIn := `{"cwd":"` + side + `","session_id":"p1","prompt":"x"}`
	o.bob.hook(sideIn, "session-start", "--agent", "claude")
	o.bob.hook(sideIn, "prompt", "--agent", "claude")
	if hits := o.asked.Load() - before; hits != 1 {
		t.Errorf("personal repo hit the stuck server %d times, want 1", hits)
	}
}

func TestTeamKeysOnTheCommandLine(t *testing.T) {
	o := newOffice(t)
	o.join()
	const value = "pw-made-up-for-a-test"
	if out, code := o.ann.with(value, "secret", "save", "SMS", "--param", "SMS_KEY=-", "--param", "SMS_URL=https://sms.example.com", "--note", "x"); code != 0 {
		t.Fatal(out)
	}
	if out, code := o.ann.as("claude", "secret", "share", "SMS", "--env", "test"); code == 0 || !strings.Contains(out, "only the user") {
		t.Errorf("an agent shared it: %s", out)
	}
	o.ann.ok("secret", "share", "SMS", "--env", "test")
	o.ann.ok("secret", "share", "SMS", "--env", "prod")
	if out := o.bob.begins("s1"); !strings.Contains(out, "SMS (the team's; opens once a colleague's memrc is on)") {
		t.Errorf("%s", out)
	}
	use := []string{"secret", "run", "SMS", "--note", "sending a test", "--", "sh", "-c", "echo got $SMS_KEY"}
	if out, code := o.bob.run(use...); code == 0 || !strings.Contains(out, "nobody has to say yes") {
		t.Errorf("%d %s", code, out)
	}
	// Ann's memrc gives them to him as soon as it's on. An agent doesn't wait
	// long for the team, so what doesn't fit is done the next time.
	for i := 0; i < 5 && !strings.Contains(o.bob.begins(fmt.Sprint("s1-", i)), "SMS (the team's; --env"); i++ {
		o.ann.begins(fmt.Sprint("a", i))
	}
	if out := o.bob.begins("s2"); !strings.Contains(out, "SMS (the team's; --env test or prod)") || strings.Contains(out, value) {
		t.Errorf("%s", out)
	}
	if out, code := o.bob.run(use...); code == 0 || !strings.Contains(out, "--env: test, prod") {
		t.Errorf("it has to be said which: %d %s", code, out)
	}
	with := append([]string{"secret", "run", "--env", "test"}, use[2:]...)
	if out, code := o.bob.as("codex", with...); code != 0 || out != "got ***\n" {
		t.Errorf("%d %q", code, out)
	}
	const fresh = "pw-made-up-for-a-test-and-longer"
	o.ann.with(fresh, "secret", "save", "SMS new", "--param", "SMS_KEY=-", "--note", "x")
	o.ann.ok("secret", "share", "SMS new", "--as", "SMS", "--env", "test")
	count := append([]string{}, with...)
	count[len(count)-1] = "printf %s $SMS_KEY | wc -c"
	if out, code := o.bob.run(count...); code != 0 || strings.TrimSpace(out) != fmt.Sprint(len(fresh)) {
		t.Errorf("he should have the new one right away: %d %q", code, out)
	}
	o.ann.ok("list")
	if out := o.ann.ok("secret", "trace", "SMS", "--json"); strings.Contains(out, value) {
		t.Error("it shows the value")
	}
	if out := o.ann.ok("secret", "trace", "SMS"); !strings.Contains(out, "Bob, codex  used test  sending a test") {
		t.Errorf("ann has one of her own by that name, but: %s", out)
	}
	if found := append(o.bob.leaks(value), o.ann.leaks(value)...); len(found) > 0 {
		t.Errorf("it's in %v", found)
	}
	out := o.bob.ok("secret", "trace", "SMS")
	if !strings.Contains(out, "Bob, codex  used test  sending a test") || !strings.Contains(out, "Ann, you  shared prod") {
		t.Errorf("%s", out)
	}
}

func TestUsingATeamKeyFromASandbox(t *testing.T) {
	o := newOffice(t)
	o.join()
	o.ann.with("pw-made-up-for-a-test", "secret", "save", "SMS", "--param", "SMS_KEY=-", "--note", "x")
	o.ann.ok("secret", "share", "SMS", "--env", "dev")
	o.ann.ok("secret", "delete", "SMS", "--yes") // her own; the team's stays
	db := filepath.Join(o.ann.home, ".memrc", "memrc.db")
	os.Chmod(db, 0o400)
	out, code := o.ann.as("codex", "secret", "run", "SMS", "--note", "in a sandbox", "--", "sh", "-c", "echo got $SMS_KEY")
	os.Chmod(db, 0o600)
	if code != 0 || out != "got ***\n" {
		t.Fatalf("%d %q", code, out)
	}
	o.ann.ok("list")
	o.bob.ok("list")
	if out := o.bob.ok("secret", "trace", "SMS"); !strings.Contains(out, "Ann, codex  used dev  in a sandbox") {
		t.Errorf("%s", out)
	}
}

func TestKeysAreFoundByTheirAddress(t *testing.T) {
	b := newBox(t)
	b.with("pw-made-up-for-a-test", "secret", "save", "app", "--param", "API_KEY=-", "--param", "API_URL=https://cf.example.top/v1", "--note", "x")
	if out := b.ok("secret", "list", "example.top"); !strings.HasPrefix(out, "app: ") {
		t.Errorf("%q", out)
	}
}
