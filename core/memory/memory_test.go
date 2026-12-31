package memory

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zriyox/memrc/internal/db"
)

var ctx = context.Background()

func setup(t *testing.T) *Service {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "memrc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	err = d.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project (id, name, created_at) VALUES ('p1', 'one', 0), ('p2', 'two', 0)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return New(d)
}

func add(t *testing.T, s *Service, d Draft, mode AddMode) AddResult {
	t.Helper()
	if d.ProjectID == "" {
		d.ProjectID = "p1"
	}
	r, err := s.Add(ctx, d, mode)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOneEntryPerFact(t *testing.T) {
	s := setup(t)
	first := add(t, s, Draft{Title: "测试库现用 B 库", Quote: "用 B 库"}, AddMode{})
	if first.Status != Created || first.Memory.Ref() != "m1" {
		t.Fatalf("first: %+v", first)
	}
	if again := add(t, s, Draft{Title: "测试库现用 B 库"}, AddMode{}); again.Status != Same || again.Memory.ID != first.Memory.ID {
		t.Fatalf("saying it again: %+v", again)
	}

	asked := add(t, s, Draft{Title: "测试库改用 C 库"}, AddMode{})
	if asked.Status != Similar || len(asked.Similar) != 1 || asked.Similar[0].ID != first.Memory.ID {
		t.Fatalf("saying it differently: %+v", asked)
	}
	if all, _ := s.List(ctx, Filter{}); len(all) != 1 {
		t.Fatalf("asking saved something: %d", len(all))
	}

	changed := add(t, s, Draft{Title: "测试库改用 C 库"}, AddMode{Update: "m1"})
	if changed.Status != Updated || changed.Memory.Quote != "用 B 库" {
		t.Fatalf("updating: %+v", changed)
	}
	if all, _ := s.List(ctx, Filter{}); len(all) != 1 || all[0].Title != "测试库改用 C 库" {
		t.Fatalf("after updating: %+v", all)
	}
	var old string
	s.db.Read().QueryRowContext(ctx, `SELECT before FROM event WHERE id = ?`, changed.EventID).Scan(&old)
	if !strings.Contains(old, "B 库") {
		t.Fatalf("the old wording is gone: %q", old)
	}

	if more := add(t, s, Draft{Title: "测试库改用 D 库"}, AddMode{ForceNew: true}); more.Status != Created {
		t.Fatalf("adding anyway: %+v", more)
	}
	if all, _ := s.List(ctx, Filter{}); len(all) != 2 {
		t.Fatalf("after adding anyway: %d", len(all))
	}
}

func TestUnrelatedMemoriesDoNotAsk(t *testing.T) {
	s := setup(t)
	add(t, s, Draft{Title: "测试库现用 B 库"}, AddMode{})
	for _, d := range []Draft{{Title: "回复要短"}, {Title: "测试库现用 B 库", ProjectID: "p2"}} {
		if r := add(t, s, d, AddMode{}); r.Status != Created {
			t.Errorf("%+v: %+v", d, r)
		}
	}
}

func TestLongChineseTitlesCatchSupersededPoliciesWithoutFalseAlarms(t *testing.T) {
	s := setup(t)
	topics := []string{
		"画布编辑器导出固定使用双声道立体声与标准采样率",
		"云端渲染队列超时定为五分钟并写明错误码",
		"管理后台表格筛选组件统一使用内置分页器",
		"桌面安装包签名脚本只认正式发行分支代码",
		"支付回调验签失败时保留原始请求头排查",
		"字幕时间轴对齐按语音停顿切分而不按字数硬切",
		"素材分片上传在断网重连后复用已有校验票据",
		"深色模式下侧边导航栏图标保持高对比度描边",
		"多语言词条校验要求中英文占位符完全一致",
		"日志归档任务每天凌晨压缩超过七天的旧文件",
		"团队共享密钥在移除成员后自动轮换会话锁",
		"本地预览窗口缩放时维持原视频画幅比例不变",
	}
	for _, title := range topics {
		if r := add(t, s, Draft{Title: "星云产品 " + title}, AddMode{ForceNew: true}); r.Status != Created {
			t.Fatalf("seed %q: %+v", title, r)
		}
	}
	oldPolicy := add(t, s, Draft{Title: "星云产品客户端暂不开源，基础模板禁止商业用途"}, AddMode{})
	if oldPolicy.Status != Created {
		t.Fatalf("old policy: %+v", oldPolicy)
	}
	// A reversed policy on the same subject shares rare words ("开源", "模板", "商业/商用") despite low raw 2-gram Jaccard.
	revised := add(t, s, Draft{Title: "星云产品开源部分均允许商业用途，基础模板也放开限制"}, AddMode{})
	if revised.Status != Similar || len(revised.Similar) == 0 || revised.Similar[0].ID != oldPolicy.Memory.ID {
		t.Fatalf("expected superseded policy match %s, got %+v", oldPolicy.Memory.Ref(), revised)
	}
	// Another note that only shares the project prefix ("星云产品") must not trigger a false positive.
	distinct := add(t, s, Draft{Title: "星云产品音频降噪默认关闭硬件回声消除开关"}, AddMode{})
	if distinct.Status != Created {
		t.Fatalf("distinct note was blocked: %+v", distinct)
	}
}

func TestGlobalCoversEveryProject(t *testing.T) {
	s := setup(t)
	if _, err := s.Add(ctx, Draft{Title: "use pnpm", Global: true}, AddMode{}); err != nil {
		t.Fatal(err)
	}
	if r := add(t, s, Draft{Title: "use pnpm"}, AddMode{}); r.Status != Same {
		t.Fatalf("a project repeated a global memory: %+v", r)
	}
}

func TestKeysAreRefused(t *testing.T) {
	s := setup(t)
	fake := "sk-" + strings.Repeat("a1", 12)
	d := Draft{ProjectID: "p1", Title: "voice api", Body: "the key is " + fake}
	if _, err := s.Add(ctx, d, AddMode{}); !errors.Is(err, ErrLooksSecret) {
		t.Fatalf("got %v", err)
	} else if strings.Contains(err.Error(), fake) {
		t.Fatal("the error repeats the key")
	}
	if r, err := s.Add(ctx, d, AddMode{NotSecret: true}); err != nil || r.Status != Created {
		t.Fatalf("overriding: %+v %v", r, err)
	}
	long := Draft{ProjectID: "p1", Title: "good build", Body: "sha256 " + strings.Repeat("9f86d081", 8)}
	if r, err := s.Add(ctx, long, AddMode{}); err != nil || r.Status != Created {
		t.Fatalf("a hash: %+v %v", r, err)
	}
}

func TestBadDrafts(t *testing.T) {
	s := setup(t)
	for _, d := range []Draft{{Title: " \n "}, {Title: strings.Repeat("长", 81)}, {Title: "x", Kind: "nonsense"}} {
		if _, err := s.Add(ctx, d, AddMode{}); err == nil {
			t.Errorf("%+v was accepted", d)
		}
	}
	if r := add(t, s, Draft{Title: "two\nlines\t here"}, AddMode{}); r.Memory.Title != "two lines here" {
		t.Errorf("title is %q", r.Memory.Title)
	}
	if _, err := s.Add(ctx, Draft{Title: "x"}, AddMode{Update: "m99"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("updating nothing gave %v", err)
	}
}

func TestNewBodyLimitPreservesExistingMemories(t *testing.T) {
	store := setup(t)
	body := strings.Repeat("砾舟🪨", 1000)
	saved := add(t, store, Draft{Title: "Orders", Body: body + "\n"}, AddMode{}).Memory
	if saved.Body != body {
		t.Fatal("the 3000-character body did not round-trip")
	}
	tooLong := Draft{ProjectID: "p1", Title: "New decision", Body: body + "字"}
	for _, mode := range []AddMode{{ForceNew: true}, {Update: saved.Ref()}} {
		if _, err := store.Add(ctx, tooLong, mode); err == nil || !strings.Contains(err.Error(), "3000") {
			t.Errorf("expected a length error, got %v", err)
		}
	}
	if rows, err := store.List(ctx, Filter{}); err != nil || len(rows) != 1 || rows[0] != saved {
		t.Fatalf("a rejected write changed the database: %v", err)
	}
}

func TestLegacyBodySurvivesQueueAndTitleChange(t *testing.T) {
	inside, outside, dir := sandboxed(t)
	body := strings.Repeat("旧", 3001)
	draft := Draft{Global: true, Dir: dir, Title: "Legacy", Body: body}
	if _, err := inside.Add(ctx, draft, AddMode{}); err == nil {
		t.Error("queued an oversized new draft")
	}
	collect(t, outside)
	if rows, err := outside.List(ctx, Filter{}); err != nil || len(rows) != 0 {
		t.Fatalf("unexpected queued write: %v", err)
	}
	if err := leave(note{Draft: draft}); err != nil {
		t.Fatal(err)
	}
	collect(t, outside)
	legacy := get(t, outside, "m1")
	if legacy.Body != body {
		t.Fatal("lost a previously queued body")
	}
	changed := add(t, outside, Draft{Title: "Corrected"}, AddMode{Update: legacy.Ref()})
	if changed.Status != Updated || get(t, outside, legacy.Ref()).Body != body {
		t.Fatal("title-only update lost the legacy body")
	}
}

func TestEveryChangeIsLaterThanTheOneBefore(t *testing.T) {
	s := setup(t)
	r, err := s.Add(ctx, Draft{Global: true, Title: "x"}, AddMode{})
	if err != nil {
		t.Fatal(err)
	}
	last := r.Memory.UpdatedAt
	for i := range 50 { // many of these happen within a millisecond
		do := s.Archive
		if i%2 == 1 {
			do = s.Restore
		}
		if _, err := do(ctx, r.Memory.ID, "you"); err != nil {
			t.Fatal(err)
		}
		m, _ := s.Get(ctx, r.Memory.ID)
		if m.UpdatedAt <= last {
			t.Fatalf("change %d happened at %d, the one before at %d", i, m.UpdatedAt, last)
		}
		last = m.UpdatedAt
	}
}
