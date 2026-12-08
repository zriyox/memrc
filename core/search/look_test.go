package search

import (
	"strings"
	"testing"

	"github.com/zriyox/memrc/core/memory"
)

// shown puts what was found in brackets.
func shown(all []Piece) string {
	var b strings.Builder
	for _, p := range all {
		if p.Hit {
			b.WriteString("[" + p.Text + "]")
		} else {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func TestWhyItWasFound(t *testing.T) {
	long := strings.Repeat("无关的话。", 30)
	for _, c := range []struct{ words, title, body, wantTitle, wantSnippet, in string }{
		{"测试", "跑测试前先编译", "", "跑[测试]前先编译", "", ""},
		{"测试集", "中文", "中文测试集在这里", "中文", "中文[测试集]在这里", InBody},
		{"memr", "Use MemRC", "", "Use [MemR]C", "", ""},
		{"install", "x", "We were installing it", "x", "We were [install]ing it", InBody},
		{"running", "x", "run it, he runs", "x", "[run] it, he [runs]", InBody},
		{"the pnpm", "the PNPM way", "the end", "the [PNPM] way", "", ""},
		{"log", "blog and LOG_FILE", "", "blog and [LOG]_FILE", "", ""},
		{"端口", "x", long + "端口是 8787" + long, "x", "…。无关的话。无关的话。无关的话。[端口]是 8787", InBody},
		{"login", "x", "## Where\n\n- `src/login.ts`: **Login**\n2. x", "x", "Where src/[login].ts: [Login] x", InBody},
		{"没有", "别的", "内容", "", "", ""},
	} {
		v, ok := NewFinder(c.words).View(c.title, Part{InBody, c.body})
		if !ok {
			if c.wantTitle != "" {
				t.Errorf("%q: not found", c.words)
			}
			continue
		}
		if got := shown(v.Title); got != c.wantTitle || c.wantTitle == "" {
			t.Errorf("%q: title %s", c.words, got)
		}
		if got := shown(v.Snippet); !strings.HasPrefix(got, c.wantSnippet) || (c.wantSnippet == "") != (got == "") || v.In != c.in {
			t.Errorf("%q: snippet %q in %q", c.words, got, v.In)
		}
	}
}

func TestLookingForSomething(t *testing.T) {
	s, m := setup(t)
	add := func(title, body, quote string) {
		save(t, m, memory.Draft{Title: title, Body: body, Quote: quote, Global: true})
	}
	add("测试要快", "", "")
	add("端口约定", "测试环境用 8787 端口", "")
	add("别的事", "", "原话里说了测试环境")
	add("发布", "先打标签", "")
	titles := func(words string) (full, part string) {
		all, err := s.Look(ctx, words, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range all {
			if f.View.All {
				full += f.Memory.Title + ";"
			} else {
				part += f.Memory.Title + ";"
			}
		}
		return full, part
	}
	if full, part := titles("测试"); !strings.HasPrefix(full, "测试要快;") || !strings.Contains(full, "端口约定;") || !strings.Contains(full, "别的事;") || part != "" {
		t.Errorf("%s | %s", full, part)
	}
	if full, part := titles("测试 端口"); full != "端口约定;" || !strings.Contains(part, "测试要快;") || !strings.Contains(part, "别的事;") {
		t.Errorf("%s | %s", full, part)
	}
	if full, _ := titles("发"); full != "发布;" {
		t.Errorf("one character: %s", full)
	}
	if full, _ := titles("878"); full != "端口约定;" {
		t.Errorf("half a number: %s", full)
	}
	all, _ := s.Look(ctx, "原话", 50)
	if len(all) != 1 || all[0].View.In != InQuote {
		t.Errorf("%+v", all)
	}
	for _, odd := range []string{"", " ", `"`, `" OR *`, "***", "的"} {
		if _, err := s.Look(ctx, odd, 50); err != nil {
			t.Errorf("%q: %v", odd, err)
		}
	}
}
