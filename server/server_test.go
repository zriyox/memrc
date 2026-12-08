package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/teamapi"
)

var (
	shop    = teamapi.RepoOf("1111111111111111111111111111111111111111", "acme/shop")
	billing = teamapi.RepoOf("2222222222222222222222222222222222222222", "acme/billing")
)

type team struct {
	t   *testing.T
	s   *Server
	url string
	dir string
}

func start(t *testing.T, o Options) *team {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s.Handler())
	t.Cleanup(func() { h.CloseClientConnections(); h.Close(); s.Close() })
	return &team{t, s, h.URL, dir}
}

// person is someone on the team. An empty token is a stranger.
type person struct {
	*team
	token, id string
	admin     bool
}

func (tm *team) join(name string) person {
	tm.t.Helper()
	var j teamapi.Joined
	if code := (person{team: tm}).ask("POST", "/v1/join", teamapi.Join{Name: name}, &j); code != 200 {
		tm.t.Fatalf("joining: %d", code)
	}
	return person{tm, j.Token, j.Member.ID, j.Member.Admin}
}

func (p person) ask(method, path string, in, out any) int {
	p.t.Helper()
	body, _ := json.Marshal(in)
	r, _ := http.NewRequest(method, p.url+path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if p.token != "" {
		r.Header.Set("Authorization", "Bearer "+p.token)
	}
	a, err := http.DefaultClient.Do(r)
	if err != nil {
		p.t.Fatal(err)
	}
	defer a.Body.Close()
	if out != nil {
		json.NewDecoder(a.Body).Decode(out)
	}
	return a.StatusCode
}

func memo(repo teamapi.Repo, title string) teamapi.Put {
	data, _ := json.Marshal(teamapi.Memory{Title: title, Kind: "project"})
	return teamapi.Put{Item: teamapi.Item{ID: uuid.NewString(), Repo: repo.ID, Kind: teamapi.KindMemory, Data: data}, Proof: repo.Proof}
}

func (p person) sync(repos ...teamapi.Repo) teamapi.Changes {
	in := teamapi.Sync{At: map[string]int64{"": 0}, Proofs: map[string]string{}}
	for _, r := range repos {
		in.At[r.ID], in.Proofs[r.ID] = 0, r.Proof
	}
	var out teamapi.Changes
	if code := p.ask("POST", "/v1/sync", in, &out); code != 200 {
		p.t.Fatalf("sync: %d", code)
	}
	return out
}

func (p person) want(code int, method, path string, in any) {
	p.t.Helper()
	if got := p.ask(method, path, in, nil); got != code {
		p.t.Errorf("%s %s: got %d, want %d", method, path, got, code)
	}
}

func TestOnlyThoseWithTheCodeSeeIt(t *testing.T) {
	tm := start(t, Options{})
	boss, ann, bob := tm.join("boss"), tm.join("ann"), tm.join("bob")
	if !boss.admin || ann.admin || bob.admin {
		t.Fatal("only the first one is admin")
	}
	ann.want(404, "PUT", "/v1/items", memo(shop, "not shared yet"))
	ann.want(200, "PUT", "/v1/repos", shop)
	ann.want(200, "PUT", "/v1/items", memo(shop, "prices are in cents"))
	ann.want(200, "PUT", "/v1/items", memo(teamapi.Repo{}, "everyone runs the checks"))

	if got := ann.sync(shop); len(got.Items) != 2 {
		t.Errorf("ann sees %d", len(got.Items))
	}
	if got := bob.sync(); len(got.Items) != 1 || got.Items[0].Seq != 1 {
		t.Errorf("bob, without the code, sees %+v", got.Items)
	}
	guess := teamapi.Repo{ID: shop.ID, Proof: billing.Proof}
	if got := bob.sync(guess); len(got.Items) != 1 || len(got.Denied) != 1 {
		t.Errorf("bob, guessing, sees %+v", got)
	}
	bob.want(404, "PUT", "/v1/items", memo(guess, "slipped in"))
	bob.want(404, "PUT", "/v1/repos", teamapi.Repo{ID: shop.ID, Proof: billing.Proof, Name: "x/y"})
	if got := boss.sync(teamapi.Repo{ID: shop.ID}); len(got.Items) != 2 {
		t.Errorf("the admin needs no code, but sees %d", len(got.Items))
	}
}

func TestAnItemCannotBeReachedThroughAnotherRepository(t *testing.T) {
	tm := start(t, Options{})
	ann, bob := tm.join("ann"), tm.join("bob")
	ann.want(200, "PUT", "/v1/repos", shop)
	bob.want(200, "PUT", "/v1/repos", billing)
	hidden := memo(shop, "prices are in cents")
	ann.want(200, "PUT", "/v1/items", hidden)
	for rev := range int64(3) {
		for _, r := range []teamapi.Repo{billing, {}} {
			try := memo(r, "mine now")
			try.Item.ID, try.Item.Rev = hidden.Item.ID, rev
			var p teamapi.Problem
			if code := bob.ask("PUT", "/v1/items", try, &p); code != 404 || p.Item != nil {
				t.Errorf("rev %d: %d, told %+v", rev, code, p.Item)
			}
		}
	}
}

func TestNobodyOverwritesAnyoneUnseen(t *testing.T) {
	tm := start(t, Options{})
	ann, bob := tm.join("ann"), tm.join("bob")
	m := memo(teamapi.Repo{}, "first")
	var first teamapi.Item
	ann.ask("PUT", "/v1/items", m, &first)
	var again teamapi.Item
	if code := ann.ask("PUT", "/v1/items", m, &again); code != 200 || again.Rev != 1 || again.Seq != first.Seq {
		t.Errorf("sending it twice: %d %+v", code, again)
	}
	change := func(title string) teamapi.Put {
		c := memo(teamapi.Repo{}, title)
		c.Item.ID, c.Item.Rev = first.ID, 1
		return c
	}
	ann.want(200, "PUT", "/v1/items", change("ann's"))
	var p teamapi.Problem
	if code := bob.ask("PUT", "/v1/items", change("bob's"), &p); code != 409 || p.Item == nil || !strings.Contains(string(p.Item.Data), "ann's") {
		t.Errorf("bob should be told what's there: %d %+v", code, p)
	}
	if got := ann.sync(); len(got.Items) != 1 || !strings.Contains(string(got.Items[0].Data), "ann's") {
		t.Errorf("%+v", got.Items)
	}
}

func TestWhatDoesNotBelongIsRefused(t *testing.T) {
	tm := start(t, Options{})
	ann := tm.join("ann")
	key := "sk-" + strings.Repeat("a1B2", 8)
	for name, data := range map[string]string{
		"a key":              `{"title":"key","kind":"project","body":"use ` + key + `"}`,
		"a key in disguise":  `{"title":"key","kind":"project","body":"use s` + key[1:] + `"}`,
		"a personal memory":  `{"title":"likes short answers","kind":"user"}`,
		"a personal path":    `{"title":"x","kind":"project","body":"see /Users` + `/ann/code"}`,
		"something unknown":  `{"title":"x","kind":"project","chat":"all of it"}`,
		"no title":           `{"title":" ","kind":"project"}`,
		"not even an object": `"hello"`,
	} {
		p := teamapi.Put{Item: teamapi.Item{ID: uuid.NewString(), Kind: teamapi.KindMemory, Data: json.RawMessage(data)}}
		if code := ann.ask("PUT", "/v1/items", p, nil); code != 400 && code != 422 {
			t.Errorf("%s: %d", name, code)
		}
	}
	p := memo(teamapi.Repo{}, "x")
	p.Item.Kind = "chat"
	ann.want(400, "PUT", "/v1/items", p)
	ann.want(400, "POST", "/v1/join", map[string]string{"name": "x", "chat": "y"})
	if got := ann.sync(); len(got.Items) != 0 {
		t.Errorf("kept %+v", got.Items)
	}
}

func TestStrangersAreTurnedAway(t *testing.T) {
	tm := start(t, Options{Password: "correct horse"})
	no := person{team: tm}
	for _, token := range []string{"", "made-up"} {
		no.token = token
		no.want(401, "POST", "/v1/sync", teamapi.Sync{})
		no.want(401, "POST", "/v1/watch", teamapi.Sync{})
		no.want(401, "PUT", "/v1/items", memo(teamapi.Repo{}, "x"))
		no.want(401, "GET", "/v1/members", nil)
	}
	no.want(403, "POST", "/v1/join", teamapi.Join{Name: "x"})
	no.want(403, "POST", "/v1/known", teamapi.Known{Password: "wrong"})
	no.want(200, "POST", "/v1/join", teamapi.Join{Name: "x", Password: "correct horse"})
	for range triesAllowed {
		no.want(403, "POST", "/v1/join", teamapi.Join{Name: "x", Password: "wrong"})
	}
	no.want(429, "POST", "/v1/join", teamapi.Join{Name: "x", Password: "correct horse"})
	for addr, ok := range map[string]bool{
		"192.168.1.5:1": true, "10.20.30.40:1": true, "127.0.0.1:1": true, "100.100.1.1:1": true, "[::1]:1": true,
		"8.8.8.8:1": false, "[2001:4860::1]:1": false, "[::ffff:8.8.8.8]:1": false, "nonsense": false,
	} {
		r := httptest.NewRequest("GET", "/v1/hello", nil)
		r.RemoteAddr = addr
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		w := httptest.NewRecorder()
		tm.s.Handler().ServeHTTP(w, r)
		if (w.Code == 200) != ok {
			t.Errorf("%s: %d", addr, w.Code)
		}
	}
	if _, err := Open(t.TempDir(), Options{Public: true}); err != ErrNeedsPassword {
		t.Errorf("a public server without a password: %v", err)
	}
}

func TestWhatPeopleAreCalled(t *testing.T) {
	tm := start(t, Options{})
	ann, bob := tm.join("ann"), tm.join("bob")
	ann.want(200, "PUT", "/v1/members/"+ann.id, map[string]string{"note": "Annie"})
	ann.want(200, "PUT", "/v1/members/"+bob.id, map[string]string{"note": " Bobby\n"})
	ann.want(400, "PUT", "/v1/members/"+bob.id, map[string]string{"note": strings.Repeat("x", maxName+1)})
	ann.want(404, "PUT", "/v1/members/nobody", map[string]string{"note": "x"})
	var all []teamapi.Member
	bob.ask("GET", "/v1/members", nil, &all)
	if len(all) != 2 || all[0].Note != "Annie" || all[1].Note != "Bobby" || all[1].Name != "bob" {
		t.Errorf("%+v", all)
	}
	ann.want(200, "DELETE", "/v1/members/"+bob.id, nil)
	ann.want(404, "PUT", "/v1/members/"+bob.id, map[string]string{"note": "gone"})
}

func TestTheAdmin(t *testing.T) {
	tm := start(t, Options{})
	boss, ann, bob := tm.join("boss"), tm.join("ann"), tm.join("bob")
	boss.want(200, "PUT", "/v1/orgs/Acme", nil)
	ann.want(403, "PUT", "/v1/orgs/someone", nil)
	ann.want(403, "PUT", "/v1/admin/"+ann.id, nil)
	ann.want(403, "DELETE", "/v1/members/"+bob.id, nil)
	ann.want(403, "GET", "/v1/repos", nil)
	var k teamapi.KnownRepos
	ann.ask("POST", "/v1/known", teamapi.Known{IDs: []string{shop.ID}}, &k)
	if len(k.IDs) != 0 || len(k.Orgs) != 1 || k.Orgs[0] != teamapi.OrgHash("ACME") {
		t.Errorf("%+v", k)
	}
	boss.want(400, "DELETE", "/v1/members/"+boss.id, nil)
	boss.want(200, "PUT", "/v1/admin/"+ann.id, nil)
	boss.want(403, "DELETE", "/v1/members/"+bob.id, nil)
	ann.want(200, "DELETE", "/v1/members/"+bob.id, nil)
	bob.want(401, "POST", "/v1/sync", teamapi.Sync{})
	ann.want(404, "PUT", "/v1/admin/nobody", nil)
	ann.want(200, "GET", "/v1/repos", nil) // still the admin after that failed
}

func TestNewsComesAtOnceButOnlyToThoseItIsFor(t *testing.T) {
	tm := start(t, Options{})
	ann, bob := tm.join("ann"), tm.join("bob")
	ann.want(200, "PUT", "/v1/repos", shop)
	listen := func(p person, in teamapi.Sync) chan string {
		body, _ := json.Marshal(in)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		r, _ := http.NewRequestWithContext(ctx, "POST", p.url+"/v1/watch", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+p.token)
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		heard := make(chan string, 100)
		go func() {
			for lines := bufio.NewScanner(a.Body); lines.Scan(); {
				if s, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
					heard <- s
				}
			}
			close(heard)
		}()
		if <-heard != "ready" {
			t.Fatal("not ready")
		}
		return heard
	}
	withCode := listen(ann, teamapi.Sync{At: map[string]int64{shop.ID: 0}, Proofs: map[string]string{shop.ID: shop.Proof}})
	without := listen(bob, teamapi.Sync{At: map[string]int64{shop.ID: 0}})
	ann.want(200, "PUT", "/v1/items", memo(shop, "x"))
	select {
	case <-withCode:
	case <-time.After(time.Second):
		t.Error("ann heard nothing")
	}
	select {
	case s := <-without:
		t.Error("bob heard", s)
	case <-time.After(100 * time.Millisecond):
	}
	ann.want(200, "DELETE", "/v1/members/"+bob.id, nil)
	select {
	case _, open := <-without:
		if open {
			t.Error("bob should be cut off")
		}
	case <-time.After(time.Second):
		t.Error("bob is still on the line")
	}
}

func TestItIsStillTheSameOneAfterMoving(t *testing.T) {
	tm := start(t, Options{})
	ann := tm.join("ann")
	ann.want(200, "PUT", "/v1/items", memo(teamapi.Repo{}, "x"))
	var was, is teamapi.Hello
	ann.ask("GET", "/v1/hello?nonce=n1", nil, &was)
	tm.s.Close()
	old, err := Open(tm.dir, Options{Moved: "http://10.0.0.2:8787"})
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	h := httptest.NewServer(old.Handler())
	defer h.Close()
	ann.url = h.URL
	var p teamapi.Problem
	if code := ann.ask("POST", "/v1/sync", teamapi.Sync{}, &p); code != 410 || p.Moved != "http://10.0.0.2:8787" {
		t.Errorf("%d %+v", code, p)
	}
	ann.ask("GET", "/v1/hello?nonce=n2", nil, &is)
	if !bytes.Equal(was.Key, is.Key) || !ed25519.Verify(is.Key, teamapi.HelloText("n2", is.Moved), is.Sig) || ed25519.Verify(is.Key, teamapi.HelloText("n3", is.Moved), is.Sig) {
		t.Error("can't tell it's the same one")
	}
}

func TestTenPeopleAtOnce(t *testing.T) {
	tm := start(t, Options{})
	var people []person
	for i := range 10 {
		people = append(people, tm.join(fmt.Sprint("p", i)))
	}
	ids := make([]string, 20)
	for i := range ids {
		m := memo(teamapi.Repo{}, fmt.Sprint("item ", i))
		ids[i] = m.Item.ID
		people[0].want(200, "PUT", "/v1/items", m)
	}
	var wg sync.WaitGroup
	for n, p := range people {
		wg.Go(func() {
			for i := range 100 {
				c := memo(teamapi.Repo{}, fmt.Sprintf("%d by %d", i, n))
				c.Item.ID, c.Item.Rev = ids[(n+i)%len(ids)], 1
				for {
					var got teamapi.Problem
					code := p.ask("PUT", "/v1/items", c, &got)
					if code == 200 {
						break
					}
					if code != 409 {
						t.Errorf("%d %s", code, got.Code)
						return
					}
					c.Item.Rev = got.Item.Rev
				}
			}
		})
	}
	wg.Wait()
	got := people[3].sync()
	total, seqs := int64(0), map[int64]bool{}
	for _, it := range got.Items {
		total += it.Rev - 1
		seqs[it.Seq] = true
	}
	if len(got.Items) != 20 || total != 1000 || len(seqs) != 20 {
		t.Errorf("%d items, %d changes, %d places", len(got.Items), total, len(seqs))
	}
}

func TestAFolderNearby(t *testing.T) {
	t.Chdir(t.TempDir())
	s, err := Open("memrc-team", Options{})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestSomeoneWhoseAIJustTalkedToUsIsHere(t *testing.T) {
	tm := start(t, Options{})
	ann, bob := tm.join("Ann"), tm.join("Bob")
	here := func() map[string]bool {
		var all []teamapi.Member
		if code := ann.ask("GET", "/v1/members", nil, &all); code != 200 {
			t.Fatal(code)
		}
		out := map[string]bool{}
		for _, m := range all {
			out[m.Name] = m.Online
		}
		return out
	}
	// Bob's window is closed: nobody is watching for him. His AI was just here, though.
	if got := here(); !got["Bob"] {
		t.Fatalf("he was here a moment ago: %v", got)
	}
	long := now() - int64(10*time.Minute/time.Millisecond)
	if err := tm.s.tx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE member SET seen_at = ? WHERE id = ?`, long, bob.id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := here(); got["Bob"] || !got["Ann"] {
		t.Fatalf("ten minutes without a word: %v", got)
	}
}

func TestAnAnswerIsNeverTooBigToRead(t *testing.T) {
	tm := start(t, Options{})
	ann := tm.join("ann")
	ann.want(200, "PUT", "/v1/repos", shop)
	// Text that grows sixfold on the way out, as < and & do.
	big := strings.Repeat("<&>", 50_000) // 150 KB kept, 900 KB sent
	const many = 90
	for i := range many {
		data, _ := json.Marshal(teamapi.Memory{Title: fmt.Sprintf("big %d", i), Body: big, Kind: "project"})
		ann.want(200, "PUT", "/v1/items", teamapi.Put{Item: teamapi.Item{ID: uuid.NewString(), Repo: shop.ID, Kind: teamapi.KindMemory, Data: data}, Proof: shop.Proof})
	}
	// Someone new asks for everything, a page at a time, as a client does.
	at := map[string]int64{"": 0, shop.ID: 0}
	got, pages := 0, 0
	for {
		var out teamapi.Changes
		body, _ := json.Marshal(teamapi.Sync{At: at, Proofs: map[string]string{shop.ID: shop.Proof}})
		r, _ := http.NewRequest("POST", tm.url+"/v1/sync", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+ann.token)
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(a.Body)
		a.Body.Close()
		if len(raw) > 16<<20 {
			t.Fatalf("a page of %d MB: more than a client reads", len(raw)>>20)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		pages++
		for _, it := range out.Items {
			got++
			at[it.Repo] = max(at[it.Repo], it.Seq)
		}
		if !out.More {
			break
		}
		if len(out.Items) == 0 || pages > 100 {
			t.Fatalf("stuck after %d pages with %d items", pages, got)
		}
	}
	if got != many || pages < 2 {
		t.Fatalf("%d items in %d pages", got, pages)
	}
}
