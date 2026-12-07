package confedit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func parseJSON(t *testing.T, src string) *JSON {
	t.Helper()
	j, err := ParseJSON([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestJSONAddingAndRemovingLeavesNoTrace(t *testing.T) {
	for name, src := range map[string]string{
		"two spaces":  "{\n  \"a\": 1,\n  \"hooks\": {\n    \"X\": [\n      {\n        \"k\": \"\\\"}]\"\n      }\n    ]\n  }\n}\n",
		"tabs":        "{\n\t\"hooks\": {\n\t\t\"X\": [\n\t\t\t1\n\t\t]\n\t},\n\t\"z\": null\n}",
		"one line":    `{"a":1,"hooks":{"X":[1, 2]}}`,
		"odd spacing": "{ \"hooks\" :\n{\"X\":[ 1 ,\n2 ]\n} , \"b\":[]}  \n\n",
		"nothing yet": "{\n  \"a\": 1\n}\n",
	} {
		j := parseJSON(t, src)
		had, _ := j.Items("hooks", "X")
		must(t, j.Append(map[string]any{"command": "a && b <c>"}, "hooks", "X"))
		must(t, j.Set(false, "memory"))
		now, err := j.Items("hooks", "X")
		must(t, err)
		if len(now) != len(had)+1 {
			t.Fatalf("%s: %d items, want %d\n%s", name, len(now), len(had)+1, j.Bytes())
		}
		must(t, j.Unset("memory"))
		if len(had) > 0 {
			must(t, j.RemoveItem(len(had), "hooks", "X"))
		} else {
			must(t, j.Unset("hooks"))
		}
		if got := string(j.Bytes()); got != src {
			t.Errorf("%s:\n got %q\nwant %q", name, got, src)
		}
	}
}

func TestJSONKeepsASlot(t *testing.T) {
	j := parseJSON(t, `{"X": [{"a": 1}, {"ours": 1}, {"b": 1}]}`)
	must(t, j.ReplaceItem(1, map[string]any{"hooks": []any{}}, "X"))
	items, _ := j.Items("X")
	if len(items) != 3 || string(items[0]) != `{"a": 1}` || string(items[2]) != `{"b": 1}` {
		t.Fatalf("%s", j.Bytes())
	}
}

func TestJSONRefusesToGuess(t *testing.T) {
	for _, src := range []string{"{", "[]", "// hi\n{}", `{"a":1,"a":2}`, `{"hooks":{"X":1,"X":2}}`, "nope"} {
		if _, err := ParseJSON([]byte(src)); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%q gave %v", src, err)
		}
	}
	j := parseJSON(t, `{"hooks": "text"}`)
	if err := j.Append(1, "hooks", "X"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("got %v", err)
	}
	if _, err := ParseJSON(nil); err != nil {
		t.Errorf("an empty file gave %v", err)
	}
}

const sampleTOML = `model = "x" # [features]
text = """
[features]
memories = true
"""

[features]
hooks = true
memories = true   # keep this comment

# about the next one
[other]
memories = true

[[list]]
memories = true
`

func TestTOMLChangesOnlyTheSwitch(t *testing.T) {
	p, _ := ParseTOML([]byte(sampleTOML))
	before, err := p.Flag("features", "memories")
	must(t, err)
	must(t, p.SetFlag("features", "memories", "false"))
	must(t, p.SetFlag("features", "added", "false"))
	must(t, p.SetFlag("memories", "use_memories", "false"))
	must(t, p.SetFlag("memories", "generate_memories", "false"))
	for _, k := range [][2]string{{"features", "memories"}, {"features", "added"}, {"memories", "use_memories"}, {"memories", "generate_memories"}} {
		if got, err := p.Flag(k[0], k[1]); err != nil || got != "false" {
			t.Errorf("%v = %q, %v\n%s", k, got, err, p.Bytes())
		}
	}
	if got, _ := p.Flag("other", "memories"); got != "true" {
		t.Error("changed the wrong table")
	}
	must(t, p.SetFlag("features", "memories", before))
	must(t, p.UnsetFlag("features", "added"))
	must(t, p.UnsetFlag("memories", "use_memories"))
	must(t, p.UnsetFlag("memories", "generate_memories"))
	if got := string(p.Bytes()); got != sampleTOML {
		t.Errorf("not restored:\n%s", got)
	}
}

func TestTOMLLineEndings(t *testing.T) {
	src := "[features]\r\nmemories = true\r\n"
	p, _ := ParseTOML([]byte(src))
	must(t, p.SetFlag("features", "memories", "false"))
	if got := string(p.Bytes()); got != "[features]\r\nmemories = false\r\n" {
		t.Errorf("%q", got)
	}
}

func TestTOMLRefusesToGuess(t *testing.T) {
	for _, src := range []string{
		"[features]\na = 1\n[features]\nb = 1\n",
		"features = { memories = true }\n",
		"features.memories = true\n",
		"[features]\nmemories = \"yes\"\n",
		"[features]\nmemories = true\nmemories = false\n",
		"x = \"\"\"\nnever ends\n",
	} {
		p, _ := ParseTOML([]byte(src))
		if err := p.SetFlag("features", "memories", "false"); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%q gave %v", src, err)
		}
	}
}

func TestWriteChecksFirst(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.json")
	os.WriteFile(path, []byte("old"), 0o644)
	_, print, _ := Read(path)
	must(t, Write(path, []byte("new"), print))
	if err := Write(path, []byte("newer"), print); !errors.Is(err, ErrChanged) {
		t.Errorf("a stale fingerprint gave %v", err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode became %v", info.Mode())
	}

	link := filepath.Join(dir, "link.json")
	os.Symlink(path, link)
	_, print, _ = Read(link)
	must(t, Write(link, []byte("via link"), print))
	if to, _ := os.Readlink(link); to != path {
		t.Error("the link is gone")
	}
	if body, _ := os.ReadFile(path); string(body) != "via link" {
		t.Errorf("wrote %q", body)
	}

	os.Chmod(path, 0o444)
	_, print, _ = Read(path)
	if err := Write(path, []byte("x"), print); err == nil {
		t.Error("overwrote a read-only file")
	}
}
