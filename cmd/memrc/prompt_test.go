package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zriyox/memrc/internal/text"
)

// told is what the prompt hook gave the agent to read.
func (b *box) told(session, said string) string {
	b.t.Helper()
	in, _ := json.Marshal(map[string]string{"cwd": b.dir, "session_id": session, "prompt": said})
	out, code, _ := b.hook(string(in), "prompt", "--agent", "claude")
	if code != 0 {
		b.t.Fatalf("exit %d: %q", code, out)
	}
	if out == "" {
		return ""
	}
	var got struct {
		HookSpecificOutput struct{ AdditionalContext string }
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		b.t.Fatalf("%v: %q", err, out)
	}
	return got.HookSpecificOutput.AdditionalContext
}

func TestWhatTheUserSaysBringsMemoriesToMind(t *testing.T) {
	b := newBox(t)
	for i := range 25 {
		b.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i))
	}
	b.ok("add", "--new", "--title", "发布通知值班群 chat_id", "--body", "往值班群发消息用 chat_id G4471，别用私信。")
	said := "发到发布通知值班群去"
	got := b.told("s1", said)
	if !strings.Contains(got, "may bear on what the user just said") || !strings.Contains(got, "m26 发布通知值班群 chat_id — ") || !strings.Contains(got, "G4471") {
		t.Fatalf("%q", got)
	}
	if got := b.told("s1", said); got != "" {
		t.Errorf("told again: %q", got)
	}
	for _, s := range []string{"好的", "用户说一下吧，你看看"} {
		if got := b.told("s2", s); got != "" {
			t.Errorf("%q: %q", s, got)
		}
	}

	// In a sandbox the database can't be written, and still nothing comes up twice.
	db := filepath.Join(b.home, ".memrc", "memrc.db")
	os.Chmod(db, 0o400)
	defer os.Chmod(db, 0o600)
	if got := b.told("s3", said); !strings.Contains(got, "m26 发布通知值班群") {
		t.Fatalf("read only: %q", got)
	}
	if got := b.told("s3", said); got != "" {
		t.Fatalf("read only, again: %q", got)
	}
	// Without a conversation to count in, it says nothing.
	if got := b.told("", said); got != "" {
		t.Fatalf("no session: %q", got)
	}
}

func TestRemindingGoesOnAndHasAFuse(t *testing.T) {
	b := newBox(t)
	var subjects []string
	for s := range 12 { // enough to say for the fuse to blow, now that some are named by title only
		var said []string
		for i := range 20 { // 60 words, as many as a search takes
			n := s*100 + i
			said = append(said, fmt.Sprintf("alpha%d bravo%d charlie%d", n, n, n))
			b.ok("add", "--new", "--title", fmt.Sprintf("alpha%d bravo%d charlie%d 的群号", n, n, n),
				"--body", strings.Repeat(fmt.Sprintf("这一条讲 alpha%d 是哪个群、群号多少、什么时候该用它。", n), 6))
		}
		subjects = append(subjects, strings.Join(said, " "))
	}
	total, notes, turns, after := 0, 0, 0, 0
	seen := map[string]bool{}
	for _, said := range subjects {
		for range 8 {
			got := b.told("long", said)
			if got == "" {
				continue
			}
			turns++
			cost := text.Estimate(got)
			if notes > 0 {
				after++
			}
			if strings.Contains(got, "that's all the reminding") {
				notes++
				cost -= 40
			}
			if cost > turnTokens {
				t.Errorf("one turn: %d tokens\n%s", cost, got)
			}
			total += cost
			for _, line := range strings.Split(got, "\n") {
				if ref, _, ok := strings.Cut(line, " alpha"); ok && strings.HasPrefix(ref, "m") {
					if seen[ref] {
						t.Errorf("%s came up twice", ref)
					}
					seen[ref] = true
				}
			}
		}
	}
	// Four subjects in, it's still reminding; the fuse blows once, and that's it.
	if notes != 1 || after != 0 || total > 10000 || total < 7500 || len(seen) < 100 { // 10,000 is what was agreed on
		t.Fatalf("%d tokens in %d turns for %d memories, said it's done %d times, spoke %d times after", total, turns, len(seen), notes, after)
	}
}

func TestAskedAboutThePastWithNothingSaved(t *testing.T) {
	b := newBox(t)
	for i := range 25 {
		b.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i))
	}
	b.ok("add", "--new", "--title", "发布通知值班群 chat_id")
	const warning = "nothing saved clearly fits"
	if got := b.told("s", "我们之前约定过发版流程吗"); !strings.Contains(got, warning) || !strings.Contains(got, "say you don't know") {
		t.Fatalf("%q", got)
	}
	// Antigravity asks again before every step, with the same words: once is enough.
	for range 3 {
		if got := b.told("s", "我们之前约定过发版流程吗"); got != "" {
			t.Fatalf("the same question again: %q", got)
		}
	}
	// Something fits: that's the answer, no warning.
	if got := b.told("s", "之前说过发到发布通知值班群"); strings.Contains(got, warning) || !strings.Contains(got, "发布通知值班群") {
		t.Fatalf("%q", got)
	}
	// It heard of it already: no warning either.
	if got := b.told("s", "之前说过发到发布通知值班群吧"); got != "" {
		t.Fatalf("%q", got)
	}
	if got := b.told("s", "发版流程现在怎么走"); got != "" { // not about the past
		t.Fatalf("%q", got)
	}
	warned := 1
	for i := range 10 { // and not forever
		if strings.Contains(b.told("s", fmt.Sprintf("上次定过的第 %d 个发版流程是什么", i)), warning) {
			warned++
		}
	}
	if warned != 5 { // five in a conversation
		t.Fatalf("warned %d times", warned)
	}

	// Something fits but there's no room left for it: that isn't "nothing saved".
	full, _ := json.Marshal(told{Full: true})
	b.file("inbox-told/"+short("full")+".json", string(full))
	os.Chmod(filepath.Join(b.home, "inbox-told"), 0o700)
	if got := b.told("full", "之前说过发到发布通知值班群"); got != "" {
		t.Fatalf("held back, and still: %q", got)
	}
}

func TestAfterAConversationIsMadeShorter(t *testing.T) {
	b := newBox(t)
	for i := range 25 {
		b.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i))
	}
	b.ok("add", "--new", "--title", "发布通知值班群 chat_id")
	said := "发到发布通知值班群去"
	start := func(source string) string {
		in, _ := json.Marshal(map[string]string{"cwd": b.dir, "session_id": "s", "source": source})
		out, _, _ := b.hook(string(in), "session-start", "--agent", "claude")
		return out
	}
	count := func() told {
		raw, err := os.ReadFile(filepath.Join(b.home, "inbox-told", short("s")+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var x told
		if err := json.Unmarshal(raw, &x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	if out := start("startup"); strings.Contains(out, "Earlier in this conversation") {
		t.Fatalf("nothing was said yet: %q", out)
	}
	b.told("s", said)
	b.told("s", "我们之前约定过发版流程吗")
	if out := start("resume"); strings.Contains(out, "Earlier in this conversation") {
		t.Fatalf("it's all still there: %q", out)
	}
	if x := count(); x.Tokens == 0 || x.Warned != 1 || len(x.IDs) != 1 {
		t.Fatalf("before: %+v", x)
	}
	out := start("compact")
	if !strings.Contains(out, "Earlier in this conversation you were reminded of:\\nm26 发布通知值班群 chat_id") {
		t.Fatalf("%q", out)
	}
	if x := count(); x.Tokens != 0 || x.Warned != 0 || x.Asked != "" || len(x.IDs) != 1 { // counting starts over
		t.Fatalf("after: %+v", x)
	}
	if got := b.told("s", said); got != "" { // its title was just said again
		t.Fatalf("%q", got)
	}
}

func TestWithNoRoomAtTheStartItIsSaidWithTheNextPrompt(t *testing.T) {
	b := newBox(t)
	for i := range 170 { // more titles than a session start has room for
		b.ok("add", "--new", "--title", fmt.Sprintf("Rule %d, written at length so the list a session starts with fills up", i))
	}
	var said []string
	for i := range 6 {
		said = append(said, fmt.Sprintf("alpha%d bravo%d charlie%d", i, i, i))
		b.ok("add", "--new", "--title", fmt.Sprintf("alpha%d bravo%d charlie%d is the group for release notes and incidents", i, i, i))
	}
	for range 2 {
		b.told("s", "post it to "+strings.Join(said, " "))
	}
	in, _ := json.Marshal(map[string]string{"cwd": b.dir, "session_id": "s", "source": "compact"})
	out, _, _ := b.hook(string(in), "session-start", "--agent", "claude")
	if !strings.Contains(out, "more. Search to find them") || strings.Contains(out, "Earlier in this conversation") {
		t.Fatalf("it should be full, and without the recap: %d characters", len([]rune(out)))
	}
	got := b.told("s", "ok go on with the next step please")
	if !strings.Contains(got, "Earlier in this conversation you were reminded of:") || strings.Count(got, "is the group for release notes") < 4 {
		t.Fatalf("%q", got)
	}
}

func TestEveryLookIsLogged(t *testing.T) {
	b := newBox(t)
	for i := range 25 {
		b.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i))
	}
	b.ok("add", "--new", "--title", "发布通知值班群 chat_id")
	b.told("s", "发到发布通知值班群去 purple-giraffe-words")
	b.told("s", "发到发布通知值班群去")
	b.told("s", "之前约定过发版流程吗")
	raw, err := os.ReadFile(filepath.Join(b.home, ".memrc", "log", "memrc.log"))
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	for _, want := range []string{"new [m26], known [], held back [], about the past false", "new [], known [m26]", "new [], known [], held back [], about the past true"} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in\n%s", want, log)
		}
	}
	if strings.Contains(log, "值班") || strings.Contains(log, "purple-giraffe") {
		t.Errorf("what the user said is in the log:\n%s", log)
	}
}

func TestGeminiIsToldAgainOnceTheConversationWasMadeShorter(t *testing.T) {
	b := newBox(t)
	for i := range 25 {
		b.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i))
	}
	b.ok("add", "--new", "--title", "发布通知值班群 chat_id")
	shorter := func(session string) {
		in, _ := json.Marshal(map[string]string{"cwd": b.dir, "session_id": session, "trigger": "auto"})
		if out, code, _ := b.hook(string(in), "pre-compress", "--agent", "gemini"); out != "" || code != 0 {
			t.Fatalf("exit %d: %q", code, out) // Gemini takes nothing from it
		}
	}
	shorter("s") // nothing was said yet, so there's nothing to say again
	if got := b.told("s", "好的继续做下一步吧"); got != "" {
		t.Fatalf("%q", got)
	}
	b.told("s", "发到发布通知值班群去")
	shorter("s")
	got := b.told("s", "好的继续做下一步吧")
	if !strings.Contains(got, "Earlier in this conversation you were reminded of:\nm26 发布通知值班群 chat_id") {
		t.Fatalf("%q", got)
	}
	if got := b.told("s", "好的继续做下一步吧"); got != "" { // once
		t.Fatalf("again: %q", got)
	}
}

func TestALikelyMemoryIsNamedByTitleOnly(t *testing.T) {
	box := newBox(t)
	for i := range 40 {
		box.ok("add", "--new", "--title", fmt.Sprintf("用户说的第 %d 件事", i), "--body", "用户要的就是这样。")
	}
	box.ok("add", "--new", "--title", "混剪配音语速实测", "--body", "批量成片的语音合成，女声每秒念四个字偏慢，男声每秒念五个字刚好。")
	got := box.told("voice", "批量成片的语音")
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 3 || lines[1] != lessSure || !regexp.MustCompile(`^m\d+ 混剪配音语速实测$`).MatchString(lines[2]) {
		t.Fatalf("got %q", got)
	}
	if again := box.told("voice", "批量成片的语音"); again != "" {
		t.Fatalf("said it twice: %q", again)
	}
}

func TestParallelSessionsHearWhatChangedLocally(t *testing.T) {
	b := newBox(t)
	b.file("other/.git/config", "[remote \"origin\"]\n\turl = git@host:me/other.git\n")
	start := func(session string) {
		in, _ := json.Marshal(map[string]string{"cwd": b.dir, "session_id": session})
		if _, code, _ := b.hook(string(in), "session-start", "--agent", "codex"); code != 0 {
			t.Fatalf("start %s: exit %d", session, code)
		}
	}
	asSession := func(session, dir string, args ...string) {
		c := b.cmd(args...)
		c.Dir = dir
		c.Env = append(c.Env, "CODEX_THREAD_ID="+session)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("memrc %v: %v\n%s", args, err, out)
		}
	}

	b.ok("add", "--title", "Old port is 8080")
	start("left")
	start("right")

	asSession("left", b.dir, "add", "--new", "--title", "Order amounts are in cents")
	asSession("left", b.dir, "add", "--new", "--global", "--title", "Commits stay under 72 characters")
	asSession("left", filepath.Join(b.home, "other"), "add", "--new", "--title", "Only for the other repo")

	if got := b.told("left", "ok"); got != "" {
		t.Fatalf("left heard its own saves: %q", got)
	}
	got := b.told("right", "ok")
	if !strings.Contains(got, "changed in another session") || !strings.Contains(got, "m2 Order amounts are in cents") ||
		!strings.Contains(got, "m3 Commits stay under 72 characters") || strings.Contains(got, "other repo") {
		t.Fatalf("right heard: %q", got)
	}
	checkMemoryIDs(t, got, "m2", "m3")
	if again := b.told("right", "ok"); again != "" {
		t.Fatalf("right heard twice: %q", again)
	}

	// Editing an older memory, archiving one right knew, and archiving a brand-new one right never saw.
	asSession("left", b.dir, "add", "--update", "m1", "--title", "Port moved to 9090")
	asSession("left", b.dir, "archive", "m3")
	asSession("left", b.dir, "add", "--new", "--title", "Fleeting note")
	asSession("left", b.dir, "archive", "m5")
	if got := b.told("left", "ok"); got != "" {
		t.Fatalf("left heard its own update or archive: %q", got)
	}
	got = b.told("right", "ok")
	if !strings.Contains(got, "m1 Port moved to 9090") || !strings.Contains(got, "no longer true: m3 Commits stay under 72 characters") ||
		strings.Contains(got, "Fleeting") {
		t.Fatalf("updates and archive: %q", got)
	}
	checkMemoryIDs(t, got, "m1", "m3")

	// A save queued inside a read-only sandbox reaches the other running session on its next prompt.
	dbPath := filepath.Join(b.home, ".memrc", "memrc.db")
	os.Chmod(dbPath, 0o400)
	asSession("left", b.dir, "add", "--new", "--title", "Queued from a sandbox")
	os.Chmod(dbPath, 0o600)
	if got := b.told("right", "ok"); !strings.Contains(got, "m6 Queued from a sandbox") {
		t.Fatalf("from sandbox: %q", got)
	}
}
