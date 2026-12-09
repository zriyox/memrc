package team

import (
	"os/exec"
	"regexp"
	"testing"
)

// What the team's server refuses; see server/items.go.
var serverRefuses = regexp.MustCompile(`/Users/[^/\s"']+/|[A-Za-z]:\\+Users\\`)

func TestPathsOnSomeonesComputerStartAtHome(t *testing.T) {
	t.Setenv("HOME", "/home/Bob")
	for in, want := range map[string]string{
		"日志在 /Users/Liuquan/work/gateway/logs 下面":                "日志在 ~/work/gateway/logs 下面",
		"项目在 /Users/Liuquan，别处没有":                                "项目在 ~，别处没有",
		"(/Users/Ann/a.txt) and \"/Users/Ann/b\"":                "(~/a.txt) and \"~/b\"",
		`Windows 上项目在 C:\Users\Liuquan\code\gateway，用 build.bat`: `Windows 上项目在 ~\code\gateway，用 build.bat`,
		`in d:\\users\\ann\\x and C:/Users/Ann/y`:                `in ~\\x and ~/y`,
		`just C:\Users\`:                          `just ~`,
		`C:\Users\刘权\code，好`:                      `~\code，好`,
		"/home/Bob/src/shop is where it is":       "~/src/shop is where it is",
		"https://git.example.com/Users/12/ stays": "https://git.example.com/Users/12/ stays",
		"/Volumes/ssd/work and ~/x stay":          "/Volumes/ssd/work and ~/x stay",
	} {
		got := homeless(in)
		if got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
		if want != "https://git.example.com/Users/12/ stays" && serverRefuses.MatchString(got) {
			t.Errorf("the server would still refuse %q", got)
		}
	}
}

// A colleague gets what was written, from home on, and nobody's user name. The
// one who wrote it keeps their own words, and it isn't sent again and again.
func TestWhatHasPathsInItIsSharedAllTheSame(t *testing.T) {
	_, h, ann, bob, a, b := pair(t)
	pr := ann.in(a)
	m := ann.adds(pr, "日志在 /Users/Ann/work/shop/logs", `Windows 上在 C:\Users\Ann\shop，用 build.bat`)
	if _, err := ann.Share(ctx, m.ID, pr.ID, pr.Root, false); err != nil {
		t.Fatal(err)
	}
	if r := ann.syncs(); r.Sent != 1 {
		t.Fatalf("sent %d", r.Sent)
	}
	bob.syncs()
	bob.want("日志在 ~/work/shop/logs")
	if got := bob.get(m.ID).Body; got != `Windows 上在 ~\shop，用 build.bat` {
		t.Errorf("bob has %q", got)
	}
	if got := ann.get(m.ID); got.Title != "日志在 /Users/Ann/work/shop/logs" {
		t.Errorf("ann's own words changed: %q", got.Title)
	}
	if r := ann.syncs(); r.Sent != 0 {
		t.Errorf("sent again: %d", r.Sent)
	}
	rb, _ := ann.Of(ctx, pr.ID)
	if err := ann.Write(ctx, rb, Page{Title: "Releasing", Body: "run /Users/Ann/work/shop/release.sh"}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	docs, err := bob.Docs(ctx, mustRepo(t, bob, b))
	if err != nil || len(docs) != 1 || docs[0].Body != "run ~/work/shop/release.sh" {
		t.Errorf("%+v %v", docs, err)
	}
	if out, _ := exec.Command("grep", "-rlaE", `Users/Ann|Users\\+Ann`, h.dir).Output(); len(out) != 0 {
		t.Errorf("the server has ann's user name: %s", out)
	}
}

func mustRepo(t *testing.T, p person, dir string) Repo {
	t.Helper()
	r, err := p.Of(ctx, p.in(dir).ID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
