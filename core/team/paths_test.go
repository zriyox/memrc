package team

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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
		"Git Bash: /c/Users/Ann/code/x":           "Git Bash: ~/code/x",
		"WSL: /mnt/c/Users/Ann/code/x":            "WSL: ~/code/x",
		"/home/Bob/src/shop is where it is":       "~/src/shop is where it is",
		`\home\Bob\src as Windows writes it`:      `~\src as Windows writes it`,
		"https://git.example.com/Users/12/ stays": "https://git.example.com/Users/12/ stays",
		"/Volumes/ssd/work and ~/x stay":          "/Volumes/ssd/work and ~/x stay",
	} {
		got := homeless(in)
		if got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
		if !strings.HasPrefix(in, "https://") && serverRefuses.MatchString(got) {
			t.Errorf("the server would still refuse %q", got)
		}
	}
}

func pathsOf(dirs ...string) paths {
	var p paths
	for i := 0; i < len(dirs); i += 2 {
		p.roots = append(p.roots, root{dirs[i], dirs[i+1], folderPattern(dirs[i+1])})
	}
	return p
}

// A file in a repository is written the same whoever wrote it, Mac or Windows,
// wherever they keep the code.
func TestAPathInARepositorySaysWhichRepository(t *testing.T) {
	t.Setenv("HOME", "/home/Bob")
	const dir = "${repo:qianjue/zriyo-director}"
	mac := pathsOf("qianjue/rea-video", "/Volumes/ssd/work/zriyo-director/vendor/rea-video", "qianjue/zriyo-director", "/Volumes/ssd/work/zriyo-director")
	win := pathsOf("qianjue/zriyo-director", `D:\code\zriyo-director`)
	for _, c := range []struct {
		where paths
		in    string
		want  string
	}{
		{mac, "看 /Volumes/ssd/work/zriyo-director/internal/x.go:10-20（还没进 main）", "看 " + dir + "/internal/x.go:10-20（还没进 main）"},
		{mac, "在 /Volumes/ssd/work/zriyo-director 里跑", "在 " + dir + " 里跑"},
		{mac, "/volumes/SSD/work/zriyo-director/a.go", dir + "/a.go"},
		{mac, "/Volumes/ssd/work/zriyo-director/vendor/rea-video/x.py", "${repo:qianjue/rea-video}/x.py"},
		{mac, "/Volumes/ssd/work/zriyo-director-old/a.go stays", "/Volumes/ssd/work/zriyo-director-old/a.go stays"},
		{mac, "/backup/Volumes/ssd/work/zriyo-director/a.go stays", "/backup/Volumes/ssd/work/zriyo-director/a.go stays"},
		{mac, "/Users/Bob/Downloads/a.mp4 isn't in one", "~/Downloads/a.mp4 isn't in one"},
		{win, `D:\code\zriyo-director\internal\x.go`, dir + "/internal/x.go"},
		{win, `"d:/Code/zriyo-director/internal/x.go"`, `"` + dir + `/internal/x.go"`},
		{win, `D:\\code\\zriyo-director\\internal\\x.go`, dir + "/internal/x.go"},
		{win, "Git Bash: /d/code/zriyo-director/internal/x.go", "Git Bash: " + dir + "/internal/x.go"},
		{win, "WSL: /mnt/d/code/zriyo-director/internal/x.go", "WSL: " + dir + "/internal/x.go"},
		{win, `D:\data\x.csv stays`, `D:\data\x.csv stays`},
	} {
		if got := c.where.out(c.in); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.in, got, c.want)
		}
	}

	// Each puts their own folder back, and what they'd send is what came.
	sent := "改 " + dir + "/internal/x.go，再看 ${repo:qianjue/qianjue-web}/src/a.ts"
	if got := win.in(sent); got != `改 D:\code\zriyo-director/internal/x.go，再看 ${repo:qianjue/qianjue-web}/src/a.ts` {
		t.Errorf("on Windows: %q", got)
	}
	if got := mac.in(sent); got != "改 /Volumes/ssd/work/zriyo-director/internal/x.go，再看 ${repo:qianjue/qianjue-web}/src/a.ts" {
		t.Errorf("on a Mac: %q", got)
	}
	for _, p := range []paths{mac, win} {
		if back := p.out(p.in(sent)); back != sent {
			t.Errorf("there and back: %q", back)
		}
	}
}

// Ann and Bob keep the code in different folders. A file Ann wrote about is
// in Bob's folder when he reads it, nobody's user name goes to the server, and
// nothing is sent again and again.
func TestWhatHasPathsInItIsSharedAllTheSame(t *testing.T) {
	_, h, ann, bob, a, b := pair(t)
	pr := ann.in(a)
	// Where each one's memrc says the code is: a temporary folder may be
	// reached through a link.
	a, b = pr.Root, bob.in(b).Root
	repo := "${repo:" + mustRepo(t, ann, a).Name + "}"
	m := ann.adds(pr, "日志在 /Users/Ann/work/shop/logs", "改 "+filepath.Join(a, "src", "price.go")+`；Windows 上在 C:\Users\Ann\shop，用 build.bat`)
	if _, err := ann.Share(ctx, m.ID, pr.ID, pr.Root, false); err != nil {
		t.Fatal(err)
	}
	if r := ann.syncs(); r.Sent != 1 {
		t.Fatalf("sent %d", r.Sent)
	}
	bob.syncs()
	bob.want("日志在 ~/work/shop/logs")
	if got, want := bob.get(m.ID).Body, "改 "+b+`/src/price.go；Windows 上在 ~\shop，用 build.bat`; got != want {
		t.Errorf("bob has\n%q\nwant\n%q", got, want)
	}
	if got := ann.get(m.ID); got.Title != "日志在 /Users/Ann/work/shop/logs" || !strings.Contains(got.Body, a) {
		t.Errorf("ann's own words changed: %+v", got)
	}
	if r := ann.syncs(); r.Sent != 0 {
		t.Errorf("ann sent again: %d", r.Sent)
	}
	if r := bob.syncs(); r.Sent != 0 {
		t.Errorf("bob sent it back: %d", r.Sent)
	}
	if err := ann.Write(ctx, mustRepo(t, ann, a), Page{Title: "Releasing", Body: "run " + filepath.Join(a, "release.sh")}, a); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	docs, err := bob.Docs(ctx, mustRepo(t, bob, b))
	if err != nil || len(docs) != 1 || docs[0].Body != "run "+b+"/release.sh" {
		t.Errorf("%+v %v", docs, err)
	}
	if out, _ := exec.Command("grep", "-rlaF", "-e", "Users/Ann", "-e", `Users\Ann`, "-e", a, h.dir).Output(); len(out) != 0 {
		t.Errorf("the server has ann's folders: %s", out)
	}
	if out, _ := exec.Command("grep", "-rlaF", repo+"/src/price.go", h.dir).Output(); len(out) == 0 {
		t.Errorf("the server doesn't say which repository")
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

// What went out before paths said which repository goes again, once: only
// ours, and only what reads differently now.
func TestWhatWentOutWithFoldersGoesAgainOnce(t *testing.T) {
	_, _, ann, bob, a, _ := pair(t)
	pr := ann.in(a)
	ann.shares(pr, "no path in it")
	withPath := ann.adds(pr, "where prices are", "in "+filepath.Join(pr.Root, "src", "price.go"))
	if _, err := ann.Share(ctx, withPath.ID, pr.ID, pr.Root, false); err != nil {
		t.Fatal(err)
	}
	ann.syncs()
	bob.syncs()
	// As an older memrc left it: sent with the folder in it.
	exec := func(p person, query string, args ...any) {
		t.Helper()
		if err := p.db.Tx(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, query, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	old := func(p person) { exec(p, `UPDATE team_memory SET sent = 'before' WHERE memory_id = ?`, withPath.ID) }
	old(ann)
	old(bob)
	migration, err := os.ReadFile(filepath.Join("..", "..", "internal", "db", "migrations", "0010_paths_for_the_team.sql"))
	if err != nil {
		t.Fatal(err)
	}
	exec(ann, string(migration))
	exec(bob, string(migration))
	if r := ann.syncs(); r.Sent != 1 {
		t.Errorf("ann sent %d, want only the one with a path", r.Sent)
	}
	if r := bob.syncs(); r.Sent != 0 {
		t.Errorf("bob sent ann's: %d", r.Sent)
	}
	if r := ann.syncs(); r.Sent != 0 {
		t.Errorf("and again: %d", r.Sent)
	}
}
