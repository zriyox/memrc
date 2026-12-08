package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var program string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "memrc-test-")
	if err != nil {
		panic(err)
	}
	program = filepath.Join(dir, "memrc")
	if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// box is a pretend computer: its own home, with one project in it.
type box struct {
	t        *testing.T
	home     string
	dir      string
	extraEnv []string
}

func newBox(t *testing.T) *box {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &box{t: t, home: home, dir: filepath.Join(home, "app")}
	b.file("app/.git/config", "[remote \"origin\"]\n\turl = git@host:me/app.git\n")
	return b
}

func (b *box) file(path, body string) {
	b.t.Helper()
	path = filepath.Join(b.home, path)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

func (b *box) cmd(args ...string) *exec.Cmd {
	c := exec.Command(program, args...)
	c.Dir = b.dir
	c.Env = append([]string{"HOME=" + b.home, "MEMRC_INBOX=" + filepath.Join(b.home, "inbox"), "PATH=" + os.Getenv("PATH")}, b.extraEnv...)
	return c
}

// run returns what memrc printed and its exit code.
func (b *box) run(args ...string) (string, int) {
	b.t.Helper()
	out, err := b.cmd(args...).CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(out), exit.ExitCode()
	}
	if err != nil {
		b.t.Fatal(err)
	}
	return string(out), 0
}

func (b *box) ok(args ...string) string {
	b.t.Helper()
	out, code := b.run(args...)
	if code != 0 {
		b.t.Fatalf("memrc %s: exit %d\n%s", strings.Join(args, " "), code, out)
	}
	return out
}

func (b *box) list() (all []view) {
	b.t.Helper()
	if err := json.Unmarshal([]byte(b.ok("list", "--all", "--json")), &all); err != nil {
		b.t.Fatal(err)
	}
	return all
}

func TestEverydayUse(t *testing.T) {
	b := newBox(t)
	if out := b.ok("add", "--title", "use pnpm", "--quote", "always pnpm"); out != "saved m1\n" {
		t.Fatalf("add: %q", out)
	}
	if out := b.ok("add", "--title", "use pnpm"); out != "already have m1\n" {
		t.Fatalf("again: %q", out)
	}
	if out, code := b.run("add", "--title", "use pnpm please"); code != 3 || !strings.Contains(out, "--update m1") {
		t.Fatalf("similar: %d %q", code, out)
	}
	b.ok("add", "--title", "use pnpm please", "--update", "m1")
	if out := b.ok("show", "m1"); !strings.Contains(out, "use pnpm please") || !strings.Contains(out, "> always pnpm") {
		t.Fatalf("show: %q", out)
	}
	b.ok("scope", "m1", "--global")
	if out := b.ok("list", "--global"); !strings.Contains(out, "m1") {
		t.Fatalf("list: %q", out)
	}
	if out := b.ok("log", "-n", "1"); !strings.Contains(out, "#3") {
		t.Fatalf("log: %q", out)
	}
	b.ok("undo", "3")
	b.ok("undo", "2")
	if got := b.list(); len(got) != 1 || got[0].Title != "use pnpm" || got[0].Project != "app" {
		t.Fatalf("after undo: %+v", got)
	}
}

func TestExitCodes(t *testing.T) {
	b := newBox(t)
	b.ok("add", "--title", "A")
	b.ok("add", "--title", "B", "--update", "m1")
	b.ok("add", "--title", "C", "--update", "m1")
	for want, args := range map[int][]string{
		1: {"add", "--title", ""},
		4: {"show", "m99"},
		5: {"add", "--title", "key sk-" + strings.Repeat("a1", 12)},
		7: {"undo", "2"},
	} {
		if out, code := b.run(args...); code != want {
			t.Errorf("%v: exit %d, want %d\n%s", args, code, want, out)
		}
	}
	b.dir = b.home
	if out, code := b.run("add", "--title", "no project here"); code != 1 || !strings.Contains(out, "--global") {
		t.Errorf("outside a project: %d %q", code, out)
	}
}

func TestLongBodyFromStandardInput(t *testing.T) {
	b := newBox(t)
	body := strings.Repeat("a line with \"quotes\" and $things\n", 500)
	c := b.cmd("add", "--title", "long", "--body", "-")
	c.Stdin = strings.NewReader(body)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if got := b.list()[0].Body; got != strings.TrimSpace(body) {
		t.Fatalf("got %d characters, want %d", len(got), len(body))
	}
}

// together runs the same thing in eight processes at once.
func together(fn func(worker int)) {
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() { fn(i) })
	}
	wg.Wait()
}

func TestEightProgramsSavingTheSameThing(t *testing.T) {
	b := newBox(t)
	together(func(int) {
		if out, code := b.run("add", "--title", "the same thing"); code != 0 {
			t.Errorf("exit %d: %s", code, out)
		}
	})
	if got := b.list(); len(got) != 1 {
		t.Fatalf("%d memories", len(got))
	}
}

func TestEightProgramsSavingDifferentThings(t *testing.T) {
	b := newBox(t)
	together(func(worker int) {
		for i := range 50 {
			if out, code := b.run("add", "--new", "--title", fmt.Sprintf("worker %d thing %d", worker, i)); code != 0 {
				t.Errorf("exit %d: %s", code, out)
			}
		}
	})
	seen := map[string]bool{}
	for _, v := range b.list() {
		seen[v.ID], seen[v.Title] = true, true
	}
	if len(seen) != 800 {
		t.Fatalf("%d different numbers and titles, want 800", len(seen))
	}
}

func TestKilledHalfway(t *testing.T) {
	b := newBox(t)
	b.ok("add", "--title", "already here")
	confirmed := map[string]bool{"already here": true}
	for i := range 20 {
		title := fmt.Sprintf("attempt %d", i)
		var out bytes.Buffer
		c := b.cmd("add", "--new", "--title", title)
		c.Stdout = &out
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(rand.IntN(8000)) * time.Microsecond)
		c.Process.Kill()
		c.Wait()
		if strings.HasPrefix(out.String(), "saved") {
			confirmed[title] = true
		}
		// Trying again must work, and must not save it twice.
		b.ok("add", "--new", "--title", title)
		confirmed[title] = true
	}
	got := map[string]int{}
	for _, v := range b.list() {
		got[v.Title]++
	}
	for title := range confirmed {
		if got[title] != 1 {
			t.Errorf("%q is there %d times", title, got[title])
		}
	}
	if out := b.ok("doctor"); !strings.Contains(out, "✓ database is sound") {
		t.Error(out)
	}
}

func TestFastEnoughNotToNotice(t *testing.T) {
	if os.Getenv("CI") != "" {
		t.Skip("how fast a shared computer is says nothing")
	}
	b := newBox(t)
	b.ok("add", "--title", "first")
	for name, args := range map[string]func(i int) []string{
		"add":  func(i int) []string { return []string{"add", "--new", "--title", fmt.Sprint("thing ", i)} },
		"show": func(int) []string { return []string{"show", "m1"} },
	} {
		var took []time.Duration
		for i := range 100 {
			start := time.Now()
			b.ok(args(i)...)
			took = append(took, time.Since(start))
		}
		slices.Sort(took)
		t.Logf("%s: half within %v, 95%% within %v", name, took[49], took[94])
		if took[94] > 50*time.Millisecond {
			t.Errorf("%s is too slow: 95%% within %v", name, took[94])
		}
	}
}

func TestExportIsReadableAndSafe(t *testing.T) {
	b := newBox(t)
	key := "sk-" + strings.Repeat("a1", 12)
	b.ok("add", "--title", "a/b: \"odd\" name?", "--body", "hello")
	b.ok("add", "--title", "has one", "--body", "it is "+key, "--not-secret", "--global")
	b.ok("add", "--title", "put away")
	b.ok("archive", "m3")
	b.ok("export")
	files, _ := filepath.Glob(filepath.Join(b.home, ".memrc/markdown/*/*.md"))
	if len(files) != 2 {
		t.Fatalf("exported %v", files)
	}
	for _, f := range files {
		if body, _ := os.ReadFile(f); bytes.Contains(body, []byte(key)) {
			t.Errorf("%s contains the key", f)
		}
	}
}

func TestFailedBackupDoesNotFailTheCommand(t *testing.T) {
	b := newBox(t)
	b.file(".memrc/backup", "a file where the folder should be")
	if out := b.ok("add", "--title", "still saved"); !strings.Contains(out, "saved m1") || !strings.Contains(out, "backup") {
		t.Fatal(out)
	}
}

func TestSetup(t *testing.T) {
	b := newBox(t)
	bin := filepath.Join(b.home, ".local/bin")
	os.MkdirAll(bin, 0o755)
	b.extraEnv = []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
	b.file(".claude/projects/-x/memory/a.md", "---\nname: a\ndescription: a thing\n---\nbody\n")
	for range 2 {
		if out := b.ok("setup"); !strings.Contains(out, "Memories ready: 1") {
			t.Fatal(out)
		}
	}
	out, err := exec.Command(filepath.Join(bin, "memrc"), "--version").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
}

func (b *box) hook(stdin string, args ...string) (out string, code int, took time.Duration) {
	b.t.Helper()
	c := b.cmd(append([]string{"hook"}, args...)...)
	c.Stdin = strings.NewReader(stdin)
	start := time.Now()
	raw, err := c.CombinedOutput()
	took = time.Since(start)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	return string(raw), code, took
}

func TestSessionStartHook(t *testing.T) {
	b := newBox(t)
	b.ok("add", "--title", "use pnpm")
	out, code, _ := b.hook(`{"cwd":"`+b.dir+`","session_id":"s"}`, "session-start", "--agent", "codex")
	var got struct {
		HookSpecificOutput struct{ HookEventName, AdditionalContext string }
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 {
		t.Fatalf("exit %d: %q", code, out)
	}
	h := got.HookSpecificOutput
	if h.HookEventName != "SessionStart" || !strings.HasPrefix(h.AdditionalContext, "memrc: your memory for app.") || !strings.Contains(h.AdditionalContext, "m1 use pnpm") {
		t.Fatalf("%+v", h)
	}
}

func TestHookNeverGetsInTheWay(t *testing.T) {
	quiet := func(b *box, name, stdin string, args ...string) {
		t.Helper()
		if out, code, took := b.hook(stdin, args...); out != "" || code != 0 || took > 1300*time.Millisecond {
			t.Errorf("%s: exit %d after %v: %q", name, code, took, out)
		}
	}
	fresh := newBox(t)
	good := `{"cwd":"` + fresh.dir + `"}`
	quiet(fresh, "no database", good, "session-start")
	if _, err := os.Stat(filepath.Join(fresh.home, ".memrc")); err == nil {
		t.Error("the hook created memrc's folder")
	}

	b := newBox(t)
	b.ok("add", "--title", "x")
	good = `{"cwd":"` + b.dir + `"}`
	for _, junk := range []string{"", "null", "[]", "{", `{"cwd":5}`, `{"cwd":"relative"}`, "\x00\xff", strings.Repeat("x", 1<<20)} {
		quiet(b, "junk input", junk, "session-start")
	}
	quiet(b, "unknown hook", good, "nonsense")
	quiet(b, "no hook", good)
	quiet(b, "bad flags", "", "session-start", "--agent")

	path := filepath.Join(b.home, ".memrc/memrc.db")
	handle, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := handle.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.ExecContext(t.Context(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	quiet(b, "locked database", good, "session-start")
	lock.ExecContext(t.Context(), "ROLLBACK")
	lock.Close()
	handle.Close()
	os.WriteFile(path, []byte(strings.Repeat("not a database ", 100)), 0o600)
	quiet(b, "damaged database", good, "session-start")
}

func TestRecall(t *testing.T) {
	b := newBox(t)
	b.ok("add", "--title", "use pnpm", "--body", "the details")
	if out := b.ok("recall", "pnpm"); !strings.Contains(out, "m1") || strings.Contains(out, "the details") {
		t.Fatal(out)
	}
	if out := b.ok("recall", "--full", "pnpm", "install"); !strings.Contains(out, "the details") {
		t.Fatal(out)
	}
	if out := b.ok("recall", "nothing-like-it"); !strings.Contains(out, "Nothing found") {
		t.Fatal(out)
	}
}

func TestASearchSaysWhenThereIsMore(t *testing.T) {
	b := newBox(t)
	for i := range 12 {
		b.ok("add", "--title", fmt.Sprintf("the deploy branch, rule %d", i), "--body", fmt.Sprintf("about deploying, part %d", i), "--new")
	}
	out := b.ok("recall", "deploy branch")
	if got := strings.Count(out, "the deploy branch"); got != 8 {
		t.Fatalf("%d shown, not 8:\n%s", got, out)
	}
	if !strings.Contains(out, "More matched") || !strings.Contains(out, "-n 20") {
		t.Fatalf("it didn't say there are more:\n%s", out)
	}
	if out := b.ok("recall", "deploy branch", "-n", "20"); strings.Count(out, "the deploy branch") != 12 || strings.Contains(out, "More matched") {
		t.Fatalf("all twelve, and nothing more to say:\n%s", out)
	}
	if out := b.ok("recall", "rule 3"); strings.Contains(out, "More matched") && strings.Count(out, "the deploy branch") < 8 {
		t.Fatalf("more than it showed room for:\n%s", out)
	}
}
