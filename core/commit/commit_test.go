package commit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// repo is a real one, with a colleague's clone.
type repo struct {
	t   *testing.T
	dir string
}

func (r repo) git(args ...string) {
	r.t.Helper()
	c := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := c.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r repo) write(file, body string) {
	r.t.Helper()
	p := filepath.Join(r.dir, file)
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r repo) commit(file, body string) {
	r.t.Helper()
	r.write(file, body)
	r.git("add", "-A")
	r.git("commit", "-qm", "change "+file)
}

const (
	before = "package price\n\nfunc total() int { return 1 }\n"
	after  = "package price\n\nfunc total() int { return 100 }\n"
	later  = "package price\n\nfunc total() int { return 200 }\n"
)

func TestHowAMemoryComparesWithTheCode(t *testing.T) {
	for name, c := range map[string]struct {
		save func(mine repo)              // what's there when it's saved
		then func(mine, theirs repo) repo // what happens next, and who looks
		want State
	}{
		"nothing happened":  {func(m repo) { m.commit("src/price.go", after) }, func(m, _ repo) repo { return m }, Fresh},
		"not pulled yet":    {func(m repo) { m.commit("src/price.go", after) }, func(_, th repo) repo { return th }, Absent},
		"on another branch": {func(m repo) { m.git("checkout", "-qb", "feature"); m.commit("src/price.go", after) }, func(m, _ repo) repo { m.git("checkout", "-q", "main"); return m }, Absent},
		"changed again":     {func(m repo) { m.commit("src/price.go", after) }, func(m, _ repo) repo { m.commit("src/price.go", later); return m }, Stale},
		"rebased": {func(m repo) { m.git("checkout", "-qb", "feature"); m.commit("src/price.go", after) }, func(m, _ repo) repo {
			m.git("checkout", "-q", "main")
			m.commit("other.go", "x")
			m.git("checkout", "-q", "feature")
			m.git("rebase", "-q", "main")
			return m
		}, Fresh},
		"squashed": {func(m repo) {
			m.git("checkout", "-qb", "feature")
			m.commit("a.go", "x")
			m.commit("src/price.go", after)
		}, func(m, _ repo) repo {
			m.git("checkout", "-q", "main")
			m.git("merge", "-q", "--squash", "feature")
			m.git("commit", "-qm", "all")
			return m
		}, Fresh},
		"reverted": {func(m repo) { m.commit("src/price.go", after) }, func(m, _ repo) repo { m.git("revert", "--no-edit", "HEAD"); return m }, Stale},
		"renamed": {func(m repo) { m.commit("src/price.go", after) }, func(m, _ repo) repo {
			m.git("mv", "src/price.go", "src/cost.go")
			m.git("commit", "-qm", "rename")
			return m
		}, Fresh},
		"deleted":             {func(m repo) { m.commit("src/price.go", after) }, func(m, _ repo) repo { m.git("rm", "-q", "src/price.go"); m.git("commit", "-qm", "gone"); return m }, Stale},
		"committed later":     {func(m repo) { m.write("src/price.go", after) }, func(m, _ repo) repo { m.git("commit", "-qam", "now"); return m }, Fresh},
		"thrown away instead": {func(m repo) { m.write("src/price.go", after) }, func(m, _ repo) repo { m.git("checkout", "-q", "--", "."); return m }, Absent},
		"a shallow clone": {func(m repo) { m.commit("src/price.go", after) }, func(m, _ repo) repo {
			r := repo{m.t, filepath.Join(m.t.TempDir(), "shallow")}
			if out, err := exec.Command("git", "clone", "-q", "--depth", "1", "file://"+m.dir, r.dir).CombinedOutput(); err != nil {
				m.t.Fatalf("%v %s", err, out)
			}
			return r
		}, Fresh},
	} {
		t.Run(name, func(t *testing.T) {
			mine := repo{t, t.TempDir()}
			mine.git("init", "-q", "-b", "main")
			mine.commit("src/price.go", before)
			theirs := repo{t, filepath.Join(t.TempDir(), "theirs")}
			if out, err := exec.Command("git", "clone", "-q", mine.dir, theirs.dir).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			c.save(mine)
			m, err := Here(context.Background(), mine.dir, "src/price.go 的 total() 返回的是分")
			if err != nil || m == nil || len(m.Files) != 1 {
				t.Fatalf("marked %+v, %v", m, err)
			}
			at := c.then(mine, theirs)
			got, err := Check(context.Background(), at.dir, *m)
			if err != nil || got != c.want {
				t.Errorf("got %q, want %q (%v)", got, c.want, err)
			}
		})
	}
}

func TestWhichFilesATextIsAbout(t *testing.T) {
	r := repo{t, t.TempDir()}
	r.git("init", "-q", "-b", "main")
	for _, f := range []string{"src/price.go", "a/index.ts", "b/index.ts", "文档/说明.md"} {
		r.commit(f, f)
	}
	for text, want := range map[string]string{
		"see src/price.go:12":          "src/price.go",
		"`price.go` has it":            "src/price.go",
		"读一下文档/说明.md":                  "", // no space in between, so there's no telling where it starts
		"读一下 文档/说明.md":                 "文档/说明.md",
		"index.ts could be either":     "",
		"b/index.ts is this one":       "b/index.ts",
		"nothing about files":          "",
		"../../etc/passwd.go and x.go": "",
	} {
		m, err := Here(context.Background(), r.dir, text)
		got := ""
		if m != nil {
			for f := range m.Files {
				got += f
			}
		}
		if err != nil || got != want {
			t.Errorf("%q is about %q, want %q (%v)", text, got, want, err)
		}
	}
}
