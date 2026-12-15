package search

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zriyox/memrc/core/memory"
)

// office is a memory store where 用户 is in most titles and 部署 in some, as in
// real ones.
func office(t *testing.T) (*Service, memory.Memory) {
	t.Helper()
	s, m := setup(t)
	for i := range 30 {
		save(t, m, memory.Draft{Title: fmt.Sprintf("用户说的第 %d 件事", i), Body: "用户要的就是这样。", Global: true})
	}
	for i := range 10 {
		save(t, m, memory.Draft{Title: fmt.Sprintf("部署第 %d 步", i), Global: true})
	}
	group := save(t, m, memory.Draft{
		Title:  "发布通知值班群 chat_id",
		Body:   strings.Repeat("前面是别的话。", 20) + "往值班群发消息用 chat_id G4471，别用私信。",
		Global: true,
	})
	return s, group
}

func recall(t *testing.T, s *Service, said string, told ...string) string {
	t.Helper()
	skip := map[string]bool{}
	for _, id := range told {
		skip[id] = true
	}
	all, err := s.Recall(ctx, said, "", skip)
	if err != nil {
		t.Fatalf("%q: %v", said, err)
	}
	var out []string
	for _, r := range all {
		if r.Maybe {
			out = append(out, "maybe "+r.Memory.Title)
		} else if !r.Told {
			out = append(out, r.Memory.Title+" — "+r.Snippet)
		}
	}
	return strings.Join(out, "\n")
}

func TestWhatTheUserSaysBringsToMind(t *testing.T) {
	s, group := office(t)
	got := recall(t, s, "发到发布通知值班群去")
	if !strings.HasPrefix(got, group.Title+" — ") || !strings.Contains(got, "chat_id G4471") || strings.Count(got, "\n") != 0 {
		t.Fatalf("got %q", got)
	}
	for _, said := range []string{
		"好的",              // too short to be about anything
		"发布通",             // too short, even though it fits
		"部署好了吗",           // one word a quarter of them have
		"用户说一下吧，你看看",      // only words everything has
		"qqq zzz nothing", // nothing at all
	} {
		if got := recall(t, s, said); got != "" {
			t.Errorf("%q brought up %q", said, got)
		}
	}
}

func TestAShortQuestionOnlyHasToBeMostlyInTheTitle(t *testing.T) {
	s, _ := office(t)
	save(t, s.memories, memory.Draft{Title: "gofumpt 只跑改过的文件", Global: true})
	if got := recall(t, s, "gofumpt"); !strings.HasPrefix(got, "gofumpt 只跑") {
		t.Fatalf("got %q", got)
	}
	// One word of a long sentence is in every other title, by chance.
	if got := recall(t, s, "我想了想这个 gofumpt 之外的别的工具还有哪些可以看看，比如静态检查那些，然后顺便帮我对比速度"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestWhatWasToldIsLeftOut(t *testing.T) {
	s, group := office(t)
	if got := recall(t, s, "发到发布通知值班群去", group.ID); got != "" {
		t.Fatalf("told again: %q", got)
	}
	// It's still said to fit, so that the caller knows the subject is the same.
	all, err := s.Recall(ctx, "发到发布通知值班群去", "", map[string]bool{group.ID: true})
	if err != nil || len(all) != 1 || !all[0].Told || all[0].Snippet != "" {
		t.Fatalf("%v %+v", err, all)
	}
}

func TestSnippetsAreShort(t *testing.T) {
	s, _ := office(t)
	all, err := s.Recall(ctx, "发到发布通知值班群去", "", nil)
	if err != nil || len(all) != 1 || utf8.RuneCountInString(all[0].Snippet) > promptSnippet {
		t.Fatalf("%v %+v", err, all)
	}
}

func TestWordsHeldTogetherByGlueMeanNothing(t *testing.T) {
	for word, want := range map[string]bool{"的决": true, "试一": true, "决定": false, "值班": false, "ab": false, "the": false} {
		if glue(word) != want {
			t.Errorf("glue(%q) = %v", word, !want)
		}
	}
	s, m := setup(t)
	save(t, m, memory.Draft{Title: "这是我的决定", Global: true})
	for i := range 60 { // enough of them for a pair nothing else has to weigh a lot
		save(t, m, memory.Draft{Title: fmt.Sprintf("别的事 %d", i), Global: true})
	}
	// 这是, 是我, 我的 and 的决 are in both and in nothing else, yet none is a word.
	w, err := s.weigher(ctx, "这是我的决心")
	if err != nil {
		t.Fatal(err)
	}
	if fits, err := w.fits(ctx, "这是我的决定"); err != nil || fits {
		t.Fatalf("%v %v", fits, err)
	}
	if got := recall(t, s, "这是我的决心"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestArchivedDoesNotComeUp(t *testing.T) {
	s, group := office(t)
	if _, err := s.memories.Archive(ctx, group.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if got := recall(t, s, "发到发布通知值班群去"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestWordsEverySentenceHasMeanNothing(t *testing.T) {
	s, m := setup(t)
	save(t, m, memory.Draft{Title: "What to do when the deploy fails", Global: true})
	for i := range 60 {
		save(t, m, memory.Draft{Title: fmt.Sprintf("别的事 %d", i), Global: true})
	}
	for _, said := range []string{"what is this about", "what should we do then", "is this the one"} {
		if got := recall(t, s, said); got != "" {
			t.Errorf("%q brought up %q", said, got)
		}
	}
	if got := recall(t, s, "the deploy fails"); !strings.HasPrefix(got, "What to do when the deploy fails") {
		t.Errorf("got %q", got)
	}
}

func TestALongTitleSharesAFewWordsWithAnything(t *testing.T) {
	s, m := setup(t)
	for i := range 60 {
		save(t, m, memory.Draft{Title: fmt.Sprintf("别的事 %d", i), Global: true})
	}
	long := save(t, m, memory.Draft{Title: "wa1 wb1 说明：wc1 wd1 we1 wf1 wg1 wh1 wi1 wj1 wk1 wl1 wm1 wn1 wo1", Global: true})
	short := save(t, m, memory.Draft{Title: "xa2 xb2 的约定", Global: true})
	// Two rare words of fifteen: worth its title, and no more.
	if got := recall(t, s, "先看一下 wa1 wb1 再说别的"); got != "maybe "+long.Title {
		t.Errorf("a long title came up: %q", got)
	}
	if got := recall(t, s, "先看一下 xa2 xb2 再说别的"); !strings.HasPrefix(got, short.Title) {
		t.Errorf("a short one didn't: %q", got)
	}
	// Most of it, and it's about that after all.
	if got := recall(t, s, "wa1 wb1 wc1 wd1 we1 wf1 wg1 wh1 怎么回事"); !strings.HasPrefix(got, long.Title) {
		t.Errorf("most of a long title: %q", got)
	}
}

func TestAStrongMatchInTheBodyComesUpWhateverTheTitle(t *testing.T) {
	s, _ := office(t)
	m := s.memories
	voice := save(t, m, memory.Draft{
		Title:  "混剪配音语速实测",
		Body:   "批量成片的语音合成，女声每秒念四个字偏慢，男声每秒念五个字刚好。",
		Global: true,
	})
	got := recall(t, s, "批量成片的语音合成每秒念几个字")
	if !strings.HasPrefix(got, voice.Title+" — ") || strings.Count(got, "\n") != 0 {
		t.Fatalf("got %q", got)
	}
	// A long message is weighed a sentence at a time. One of several has to be
	// surer to be told, none is named on the off chance, and the rest brings
	// nothing.
	rest := "先说一下背景，今天时间比较紧，下午还有两个会议，回答尽量简短，先给结论再列要点，不需要寒暄客套。"
	if got := recall(t, s, rest+"批量成片的语音合成，女声和男声每秒念几个字才刚好"); !strings.HasPrefix(got, voice.Title+" — ") {
		t.Errorf("in a long message: %q", got)
	}
	if got := recall(t, s, rest+"批量成片的语音合成偏慢"); got != "" {
		t.Errorf("a long message named %q", got)
	}
	if got := recall(t, s, rest+"然后我们再看下一步怎么安排比较合适。"); got != "" {
		t.Errorf("a long message brought to mind %q", got)
	}
	// A word or two in a body is what any remark shares with something.
	for _, said := range []string{"这个语音怎么样", "帮我看看每秒多少请求"} {
		if got := recall(t, s, said); got != "" {
			t.Errorf("%q brought to mind %q", said, got)
		}
	}
}

func TestALikelyMatchIsNamedByTitleOnly(t *testing.T) {
	s, _ := office(t)
	voice := save(t, s.memories, memory.Draft{
		Title:  "混剪配音语速实测",
		Body:   "批量成片的语音合成，女声每秒念四个字偏慢，男声每秒念五个字刚好。",
		Global: true,
	})
	if got := recall(t, s, "批量成片的语音"); got != "maybe "+voice.Title {
		t.Fatalf("got %q", got)
	}
	// Told once, it isn't named again.
	if got := recall(t, s, "批量成片的语音", voice.ID); got != "" {
		t.Fatalf("got %q", got)
	}
}

// In a store that is all Chinese, every English word is rare.
func TestHowPeopleTalkIsNotWhatTheyTalkAbout(t *testing.T) {
	s, m := setup(t)
	for i := range 60 {
		save(t, m, memory.Draft{Title: fmt.Sprintf("别的事 %d", i), Global: true})
	}
	save(t, m, memory.Draft{
		Title:  "Pi setup",
		Body:   "The most common cause is an update that changes the entire source copy, so check each step 12 times before the next release.",
		Global: true,
	})
	save(t, m, memory.Draft{Title: "先别自己直接改完", Body: "现在开始，做完一步再说下一步。", Global: true})
	for _, said := range []string{
		"The most common cause is a step that copies the entire source before the update. Check each release, then change the next step 12 times.",
		"现在先别直接开始，做完一步再说",
		"这个状态不行",
	} {
		if got := recall(t, s, said); got != "" {
			t.Errorf("%q brought up %q", said, got)
		}
	}
}

func TestAWeakMatchBesideAStrongOneIsLeftOut(t *testing.T) {
	s, _ := office(t)
	voice := save(t, s.memories, memory.Draft{Title: "混剪配音语速实测", Body: "批量成片的语音合成，女声每秒念四个字偏慢。", Global: true})
	weak := save(t, s.memories, memory.Draft{Title: "成片封面", Body: "批量成片的封面用第一帧。", Global: true})
	if got := recall(t, s, "批量成片封面"); !strings.Contains(got, weak.Title) {
		t.Fatalf("it should come up by itself: %q", got)
	}
	got := recall(t, s, "混剪配音语速实测，批量成片的语音合成女声每秒念几个字")
	if !strings.HasPrefix(got, voice.Title+" — ") || strings.Contains(got, weak.Title) {
		t.Fatalf("got %q", got)
	}
}

// 配音语速 is two words, however many pairs of characters there are in it.
func TestPairsThatOverlapCountOnce(t *testing.T) {
	s, m := setup(t)
	for i := range 20 {
		save(t, m, memory.Draft{Title: fmt.Sprintf("别的事 %d", i), Global: true})
	}
	for said, want := range map[string]int{"配音语速": 2, "配音，语速": 2, "配音": 1, "配音 gofumpt 配音": 2, "直接开始": 0, "12 the": 0, "gofumpt 时 x": 1} {
		w, err := s.weigher(ctx, said)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := w.shared(ctx, "配音语速 gofumpt 直接开始 12 the 时"); err != nil || got.words != want {
			t.Errorf("%q shares %d, want %d (%v)", said, got.words, want, err)
		}
	}
}
