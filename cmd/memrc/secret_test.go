package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// fakeKey is made up, and different each time.
func fakeKey(i int) string { return "sk-" + fmt.Sprintf("%d", i) + strings.Repeat("aB3x", 7) }

func (b *box) paste(agent, message string) string {
	b.t.Helper()
	if _, err := os.Stat(filepath.Join(b.home, ".memrc")); err != nil {
		b.ok("list") // hooks don't set anything up themselves
	}
	in, _ := json.Marshal(map[string]string{"cwd": b.dir, "prompt": message})
	out, code, _ := b.hook(string(in), "prompt", "--agent", agent)
	if code != 0 {
		b.t.Fatalf("exit %d", code)
	}
	return out
}

// kref pulls the k-number out of what the hook said.
func (b *box) kref(said string) string {
	b.t.Helper()
	m := regexp.MustCompile(`\((k\d+), `).FindStringSubmatch(said)
	if m == nil {
		b.t.Fatalf("no key noticed in %q", said)
	}
	return m[1]
}

func (b *box) as(agent string, args ...string) (string, int) {
	b.t.Helper()
	b.extraEnv = []string{"MEMRC_AGENT=" + agent}
	defer func() { b.extraEnv = nil }()
	return b.run(args...)
}

func (b *box) saveKey(name, param, key string) {
	b.t.Helper()
	ref := b.kref(b.paste("claude", "key: "+key))
	b.ok("secret", "save", name, "--param", param+"=@"+ref, "--note", "set it up")
}

func (b *box) with(stdin string, args ...string) (string, int) {
	b.t.Helper()
	c := b.cmd(args...)
	c.Stdin = strings.NewReader(stdin)
	out, _ := c.CombinedOutput()
	return string(out), c.ProcessState.ExitCode()
}

// leaks lists files under the home folder that contain any of these.
func (b *box) leaks(values ...string) (found []string) {
	b.t.Helper()
	for _, top := range []string{b.home, filepath.Join(b.home, "inbox")} {
		filepath.WalkDir(top, func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			body, _ := os.ReadFile(path)
			for _, v := range values {
				if bytes.Contains(body, []byte(v)) {
					found = append(found, strings.TrimPrefix(path, b.home+"/"))
				}
			}
			return nil
		})
	}
	return found
}

func TestKeyNeverLeaks(t *testing.T) {
	b := newBox(t)
	old, next := fakeKey(1), fakeKey(2)
	said := b.paste("codex", "用这个 "+old+" 调接口")
	if strings.Contains(said, old) {
		t.Fatal("the hook repeated the key")
	}
	ref := b.kref(said)
	b.ok("secret", "save", "Voice API", "--param", "FISH_URL=https://api.example.com", "--param", "FISH_API_KEY=@"+ref, "--note", "set it up")
	for _, args := range [][]string{
		{"secret", "save", "x", "--param", "A_KEY=" + old, "--note", "n"},
		{"secret", "save", "x", "--param", "A=" + old, "--note", "n"},
		{"secret", "run", "Voice API", "--note", "with " + old, "--", "true"},
	} {
		if out, code := b.run(args...); code == 0 || strings.Contains(out, old) {
			t.Errorf("%v: exit %d %q", args[:3], code, out)
		}
	}

	// While it runs, the key is in the command's environment and nowhere else.
	c := b.cmd("secret", "run", "Voice API", "--note", "wait", "--", "sh", "-c", `test -n "$FISH_API_KEY" && sleep 1.25`)
	c.Start()
	time.Sleep(400 * time.Millisecond)
	ps, _ := exec.Command("ps", "-axww", "-o", "args=").Output()
	if bytes.Contains(ps, []byte(old)) || !bytes.Contains(ps, []byte("sleep 1.25")) {
		t.Error("the key is in a command line, or the command isn't running")
	}
	c.Wait()

	for _, args := range [][]string{
		{"secret", "run", "Voice API", "--note", "print it", "--", "sh", "-c", "echo $FISH_API_KEY; echo $FISH_API_KEY >&2"},
		{"secret", "list"},
		{"secret", "list", "--json"},
		{"secret", "trace", "Voice API", "--json"},
		{"log"},
		{"index"},
		{"secret", "run", "Voice API", "--note", "fail", "--", "no-such-command"},
	} {
		if out, _ := b.run(args...); strings.Contains(out, old) {
			t.Errorf("%v shows the key", args)
		}
	}
	if out, code := b.with(next, "secret", "replace", "Voice API", "FISH_API_KEY", "--yes"); code != 0 || strings.Contains(out, next) {
		t.Fatalf("exit %d %q", code, out)
	}
	b.ok("secret", "revert", "Voice API", "FISH_API_KEY")
	b.ok("add", "--title", "a memory")
	b.ok("export")
	b.file(".claude/projects/-x/memory/a.md", "---\nname: a\ndescription: a\n---\nb\n")
	b.ok("secret", "scan")
	b.ok("secret", "check", filepath.Join(b.dir, ".git/config"))
	os.RemoveAll(filepath.Join(b.home, ".memrc/backup"))
	b.ok("list")
	if backups, _ := filepath.Glob(filepath.Join(b.home, ".memrc/backup/memrc-*.db")); len(backups) != 1 {
		t.Error("no backup to look in")
	}
	if found := b.leaks(old, next); len(found) > 0 {
		t.Errorf("found in %v", found)
	}
}

func TestOneEntryPerKey(t *testing.T) {
	b := newBox(t)
	key := fakeKey(1)
	ref := ""
	for range 5 {
		for _, agent := range []string{"claude", "codex"} {
			got := b.kref(b.paste(agent, "又发一次 "+key))
			if ref != "" && got != ref {
				t.Fatalf("%s became %s", ref, got)
			}
			ref = got
		}
	}
	b.as("claude", "secret", "save", "Voice API", "--param", "FISH_API_KEY=@"+ref, "--note", "set it up")
	if said := b.paste("codex", "还是 "+key); !strings.Contains(said, "has already: Voice API FISH_API_KEY") {
		t.Fatal(said)
	}
	for range 3 {
		for _, agent := range []string{"claude", "codex"} {
			for _, note := range []string{"test the voice", "make a clip"} {
				if out, code := b.as(agent, "secret", "run", "Voice API", "--note", note, "--", "true"); code != 0 {
					t.Fatal(out)
				}
			}
		}
	}
	var keys []keyView
	json.Unmarshal([]byte(b.ok("secret", "list", "--json")), &keys)
	if len(keys) != 1 || len(keys[0].Params) != 1 {
		t.Fatalf("%+v", keys)
	}
	trace := b.ok("secret", "trace", "Voice API")
	if n := strings.Count(trace, "\n"); n != 5 || strings.Count(trace, "(3 times)") != 4 {
		t.Fatalf("%d lines:\n%s", n, trace)
	}
}

func TestOutputIsMasked(t *testing.T) {
	b := newBox(t)
	key := fakeKey(1)
	b.saveKey("x", "K_KEY", key)
	for name, script := range map[string]string{
		"plain":        `echo "$K_KEY"`,
		"error":        `echo "$K_KEY" >&2`,
		"in pieces":    `printf %s "${K_KEY%???????}"; sleep 0.2; k="$K_KEY"; printf '%s\n' "${k#"${k%???????}"}"`,
		"byte by byte": `printf %s "$K_KEY" | while IFS= read -r -n1 c; do printf %s "$c"; done; echo`,
		"in a crowd":   `head -c 300000 /dev/zero | tr '\0' x; printf %s "$K_KEY"; head -c 300000 /dev/zero | tr '\0' y; echo`,
		"twice":        `echo "$K_KEY$K_KEY"`,
	} {
		out := b.ok("secret", "run", "x", "--note", "print", "--", "bash", "-c", script)
		if strings.Contains(out, key) || !strings.Contains(out, "***") {
			t.Errorf("%s: %d bytes, masked=%v", name, len(out), strings.Contains(out, "***"))
		}
		if name == "in a crowd" && len(out) != 600000+len("***\n") {
			t.Errorf("%s: %d bytes", name, len(out))
		}
	}
	if out := b.ok("secret", "run", "x", "--note", "almost", "--", "bash", "-c", `printf %s "${K_KEY%?}"`); out != key[:len(key)-1] {
		t.Error("output that only starts like a key was lost")
	}
}

func TestRunEndsLikeTheCommand(t *testing.T) {
	b := newBox(t)
	b.saveKey("x", "K_KEY", fakeKey(1))
	for script, want := range map[string]int{"true": 0, "exit 7": 7, "kill -9 $$": 137} {
		if out, code := b.run("secret", "run", "x", "--note", "n", "--", "sh", "-c", script); code != want {
			t.Errorf("%s: exit %d, want %d %s", script, code, want, out)
		}
	}
	if out, code := b.run("secret", "run", "x", "--", "true"); code == 0 || !strings.Contains(out, "--note") {
		t.Errorf("without a note: exit %d %s", code, out)
	}
	if out, code := b.run("secret", "run", "nope", "--note", "n", "--", "true"); code != 4 {
		t.Errorf("unknown key: exit %d %s", code, out)
	}
}

func TestReplacingAKeyInFiles(t *testing.T) {
	b := newBox(t)
	old, next := fakeKey(1), fakeKey(2)
	b.saveKey("x", "K_KEY", old)
	b.file("app/.env", "A=1\nK_KEY="+old+"\n")
	b.file("app/sub/config.yml", "key: '"+old+"' # "+old+"\n")
	b.file("app/both.txt", old+" "+next+"\n")
	b.file("app/node_modules/x.js", old)
	b.file("app/.git/x", old)
	b.file("app/big.txt", strings.Repeat("x", 1<<20)+old)
	b.file("app/binary", "\x00"+old)
	b.file(".zshrc", "export K_KEY="+old+"\n")
	before := map[string]string{}
	for _, f := range []string{"app/.env", "app/sub/config.yml", "app/both.txt", "app/node_modules/x.js", "app/.git/x", "app/big.txt", "app/binary", ".zshrc"} {
		before[f] = b.read(f)
	}
	out, code := b.with(next, "secret", "replace", "x", "K_KEY")
	if code == 0 || strings.Contains(out, old) || strings.Contains(out, next) || !strings.Contains(out, "app/.env:2") || !strings.Contains(out, "sub/config.yml:1") || !strings.Contains(out, ".zshrc:1") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, f := range []string{"node_modules", ".git/x", "big.txt", "binary"} {
		if strings.Contains(out, f) {
			t.Errorf("looked in %s", f)
		}
	}
	out, code = b.with(next, "secret", "replace", "x", "K_KEY", "--yes")
	if code != 0 || !strings.Contains(out, "3 files updated") || !strings.Contains(out, "both.txt") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for f, want := range before {
		switch f {
		case "app/.env", "app/sub/config.yml", ".zshrc":
			want = strings.ReplaceAll(want, old, next)
		}
		if b.read(f) != want {
			t.Errorf("%s is wrong", f)
		}
	}
	if trace := b.ok("secret", "trace", "x"); !strings.Contains(trace, "replaced; 3 files updated") || !strings.Contains(trace, "[old value]") {
		t.Error(trace)
	}
	if log := b.ok("log"); !strings.Contains(log, "key_replace x") {
		t.Error(log)
	}
	if said := b.paste("codex", old); !strings.Contains(said, "old value of x K_KEY") {
		t.Error(said)
	}
	os.RemoveAll(filepath.Join(b.home, "app/binary")) // has the old one on purpose
	b.ok("secret", "revert", "x", "K_KEY")
	for f, want := range before {
		if f != "app/binary" && b.read(f) != want {
			t.Errorf("%s wasn't put back", f)
		}
	}
	b.ok("secret", "run", "x", "--note", "check", "--", "sh", "-c", `test ${#K_KEY} = `+fmt.Sprint(len(old)))
	if out, code := b.run("secret", "check", filepath.Join(b.home, "app/.env")); code == 0 || !strings.Contains(out, ".env:2 has the value of x K_KEY") {
		t.Errorf("exit %d %s", code, out)
	}
}

func TestSharedPasswords(t *testing.T) {
	b := newBox(t)
	pass := "hunter2!Hunter9"
	for _, server := range []string{"one", "two", "three"} {
		if out, code := b.with(pass, "secret", "save", server, "--param", "SSH_HOST="+server, "--param", "SSH_PASSWORD=-", "--note", "log in"); code != 0 {
			t.Fatal(out)
		}
	}
	if list := b.ok("secret", "list"); strings.Count(list, "same as") != 3 {
		t.Fatal(list)
	}
	is := func(server, want string) {
		t.Helper()
		out, code := b.run("secret", "run", server, "--note", "check", "--", "sh", "-c", `printf %s "$SSH_PASSWORD" | shasum | cut -c1-8`)
		c := exec.Command("sh", "-c", `printf %s "$0" | shasum | cut -c1-8`, want)
		sum, _ := c.Output()
		if code != 0 || out != string(sum) {
			t.Errorf("%s has the wrong password (exit %d)", server, code)
		}
	}
	if out, code := b.with("n3w-Password", "secret", "replace", "one", "SSH_PASSWORD"); code == 0 || !strings.Contains(out, "--together") {
		t.Fatalf("exit %d %s", code, out)
	}
	b.with("n3w-Password", "secret", "replace", "one", "SSH_PASSWORD", "--alone")
	is("one", "n3w-Password")
	is("two", pass)
	is("three", pass)
	b.with("b0th-Password", "secret", "replace", "three", "SSH_PASSWORD", "--together")
	is("one", "n3w-Password")
	is("two", "b0th-Password")
	is("three", "b0th-Password")
	b.ok("secret", "delete", "two", "--yes")
	is("three", "b0th-Password")
	b.ok("secret", "revert", "one", "SSH_PASSWORD")
	is("one", pass)
	b.ok("secret", "delete", "one", "--yes")
	b.ok("secret", "delete", "three", "--yes")
	if out := b.ok("secret", "list"); out != "" {
		t.Error(out)
	}
}

func TestTamperingIsNoticed(t *testing.T) {
	b := newBox(t)
	b.saveKey("one", "K_KEY", fakeKey(1))
	b.saveKey("two", "K_KEY", fakeKey(2))
	d, err := sql.Open("sqlite", filepath.Join(b.home, ".memrc/memrc.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`UPDATE secret_param SET cipher = (SELECT o.cipher FROM secret_param o WHERE o.rowid <> secret_param.rowid) WHERE secret_id = (SELECT id FROM secret WHERE name = 'one')`); err != nil {
		t.Fatal(err)
	}
	if out, code := b.run("secret", "run", "one", "--note", "n", "--", "sh", "-c", "echo $K_KEY"); code == 0 || !strings.Contains(out, "can't be unlocked") {
		t.Errorf("exit %d %s", code, out)
	}
	b.ok("secret", "run", "two", "--note", "n", "--", "true")
	b.ok("secret", "list")
}

func TestRecoveryCode(t *testing.T) {
	b := newBox(t)
	b.saveKey("x", "K_KEY", fakeKey(1))
	code := b.ok("key", "export")
	path := filepath.Join(b.home, ".config/memrc/key")
	os.Remove(path)
	if out, exit := b.run("secret", "run", "x", "--note", "n", "--", "true"); exit == 0 || !strings.Contains(out, "memrc key import") {
		t.Fatalf("exit %d %s", exit, out)
	}
	if said := b.paste("codex", fakeKey(9)); said != "" {
		t.Error("made a new master key over the lost one")
	}
	b.ok("secret", "list")
	b.ok("secret", "trace", "x")
	other := newBox(t)
	other.saveKey("y", "K_KEY", fakeKey(3))
	if out, exit := b.with(other.ok("key", "export"), "key", "import"); exit == 0 || !strings.Contains(out, "not for these keys") {
		t.Errorf("someone else's code: exit %d %s", exit, out)
	}
	if out, exit := b.with(code, "key", "import"); exit != 0 {
		t.Fatal(out)
	}
	b.ok("secret", "run", "x", "--note", "n", "--", "sh", "-c", `test -n "$K_KEY"`)
	os.Chmod(path, 0o644)
	if out, exit := b.run("secret", "run", "x", "--note", "n", "--", "true"); exit == 0 || !strings.Contains(out, "chmod 600") {
		t.Errorf("loose key file: exit %d %s", exit, out)
	}
}

func TestScanningOldChats(t *testing.T) {
	b := newBox(t)
	claude := func(text string, day int) string {
		c, _ := json.Marshal(text)
		return fmt.Sprintf(`{"type":"user","timestamp":"2026-03-%02dT10:00:00Z","message":{"role":"user","content":%s}}`+"\n", day, c)
	}
	codex := func(text string, day int) string {
		c, _ := json.Marshal(text)
		return fmt.Sprintf(`{"type":"response_item","timestamp":"2026-03-%02dT10:00:00Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%s}]}}`+"\n", day, c)
	}
	b.file(".claude/projects/-x/memory/a.md", "---\nname: a\ndescription: a\n---\nb\n")
	b.file(".claude/projects/-x/one.jsonl", claude("用这个 "+fakeKey(1)+" 去调配音接口，记得先测一下再跑完整的片子，不要一次跑完", 1)+
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"`+fakeKey(7)+`"}]}}`+"\n"+
		`{"type":"user","toolUseResult":{},"message":{"role":"user","content":[{"type":"tool_result","content":"`+fakeKey(8)+`"}]}}`+"\n"+
		claude("password is hunter2xyz9", 2))
	b.file(".claude/projects/-x/one/subagents/agent.jsonl", claude(fakeKey(9), 1))
	b.file(".codex/sessions/2026/03/a.jsonl", codex(fakeKey(3), 3)+codex("again "+fakeKey(1), 4))
	b.file(".codex/sessions/2026/03/b.jsonl", codex("密码：Zr1yo@2026x", 5)+codex("# AGENTS.md "+fakeKey(6), 5))
	for i := range 400 {
		b.file(fmt.Sprintf(".claude/projects/-y/filler%03d.jsonl", i), strings.Repeat(claude("nothing to see", 1), 40))
	}
	b.file(".claude/projects/-z/last.jsonl", claude("token: 9f8e7d6c5b", 6))
	before := map[string]string{}
	filepath.WalkDir(b.home, func(p string, e fs.DirEntry, err error) error {
		if strings.HasSuffix(p, ".jsonl") {
			body, _ := os.ReadFile(p)
			before[p] = string(body)
		}
		return nil
	})
	b.ok("list")
	stopped := false
	for i := 0; i < 20 && !stopped; i++ {
		c := b.cmd("secret", "scan")
		var out bytes.Buffer
		c.Stdout = &out
		c.Start()
		time.Sleep(time.Duration(15+3*i) * time.Millisecond)
		c.Process.Signal(os.Interrupt)
		c.Wait()
		stopped = strings.Contains(out.String(), "Stopped")
	}
	if !stopped {
		t.Error("never managed to stop it halfway")
	}
	b.ok("secret", "scan")
	var keys []keyView
	json.Unmarshal([]byte(b.ok("secret", "list", "--json")), &keys)
	if len(keys) != 5 {
		t.Fatalf("found %d: %+v", len(keys), keys)
	}
	if out := b.ok("secret", "scan"); !strings.HasPrefix(out[strings.LastIndex(out, "\n0")+1:], "0 new keys") {
		t.Errorf("a second look: %q", out)
	}
	var all string
	for _, k := range keys {
		all += b.ok("secret", "trace", k.Name)
	}
	for _, want := range []string{"03-01  claude  用这个 *** 去调配音接口", "03-04  codex   again ***", "03-06  claude  token: ***", "03-05  codex   密码：***"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	for p, body := range before {
		if now, _ := os.ReadFile(p); string(now) != body {
			t.Errorf("%s changed", p)
		}
	}
}

func TestKeysAtTheStartOfASession(t *testing.T) {
	b := newBox(t)
	b.saveKey("Voice API", "FISH_API_KEY", fakeKey(1))
	out := b.ok("index")
	if !strings.Contains(out, "Voice API (FISH_API_KEY)") || strings.Contains(out, fakeKey(1)) {
		t.Fatal(out)
	}
	for i := range 60 {
		b.saveKey(fmt.Sprintf("service number %d", i), fmt.Sprintf("SOME_LONG_PARAMETER_NAME_%d", i), fakeKey(100+i))
	}
	out = b.ok("index")
	section := out[strings.Index(out, "Keys ("):]
	if i := strings.Index(section, "\n\n"); i > 0 {
		section = section[:i]
	}
	if len(section)/4 > 340 || !strings.Contains(out, "more: ") {
		t.Errorf("%d characters of keys", len(section))
	}
}

func TestTraceSaysWhereAndWhich(t *testing.T) {
	b := newBox(t)
	var args []string
	for i := range 20 { // servers have a lot of these
		args = append(args, "--param", fmt.Sprintf("OPTION_%d=%d", i, i))
	}
	b.ok(append([]string{"secret", "save", "Server", "--param", "SSH_HOST=192.0.2.1", "--note", "set up"}, args...)...)
	b.ok("secret", "run", "Server", "--note", "log in", "--", "sh", "-c", "echo $SSH_HOST")
	if out := b.ok("secret", "run", "Server", "--note", "just one", "--param", "OPTION_3", "--", "sh", "-c", "echo [$OPTION_3$OPTION_4]"); !strings.Contains(out, "[3]") {
		t.Errorf("got more than it asked for: %s", out)
	}
	if out, code := b.run("secret", "run", "Server", "--note", "x", "--param", "NOPE", "--", "true"); code == 0 {
		t.Error(out)
	}
	trace := b.ok("secret", "trace", "Server")
	for _, want := range []string{"log in, in app: SSH_HOST\n", "just one, in app: OPTION_3\n"} {
		if !strings.Contains(trace, want) {
			t.Errorf("missing %q in\n%s", want, trace)
		}
	}
}
