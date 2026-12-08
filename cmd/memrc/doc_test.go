package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const loginPage = "Signs people in.\n\n- `app/price.go`: `Price()`"

func TestTheCodeMap(t *testing.T) {
	o := newOffice(t)
	o.ann.file("app/price.go", "package price\n\nfunc Price() {}\n")
	if out, code := o.ann.run("doc", "save", "Prices", "--map", "--body", loginPage); code == 0 {
		t.Errorf("there's no team to save it for: %s", out)
	}
	o.join()
	for _, bad := range []string{"no files at all", "`app/gone.go`", "`price.go` has `Gone()`"} {
		if out, code := o.ann.run("doc", "save", "Prices", "--map", "--body", bad); code == 0 {
			t.Errorf("%q isn't real, but: %s", bad, out)
		}
	}
	if out, code := o.ann.run("doc", "save", "Keys", "--body", "the key is "+"sk-"+strings.Repeat("a1B2", 10)); code != 5 {
		t.Errorf("a key got through: %d %s", code, out)
	}
	o.ann.ok("doc", "save", "Prices", "--map", "--body", "`price.go` has `Price()`. First.")
	o.ann.ok("doc", "save", "prices", "--map", "--body", "`price.go` has `Price()`. Second.")
	o.ann.ok("doc", "save", "How to release", "--body", "Push the button.")
	start := o.bob.begins("s1")
	for _, want := range []string{"How to release", "Prices", "doc save"} {
		if !strings.Contains(strings.ToLower(start), strings.ToLower(want)) {
			t.Errorf("bob's session should mention %s: %s", want, start)
		}
	}
	if out := o.bob.ok("doc"); strings.Count(out, "map  ") != 1 || strings.Count(out, "doc  ") != 1 {
		t.Errorf("%s", out)
	}
	if out := o.bob.ok("doc", "show", "PRICES"); !strings.Contains(out, "Second.") || !strings.Contains(out, "(Ann)") || !strings.Contains(out, "[your code doesn't have this change]") {
		t.Errorf("%s", out)
	}
	o.bob.file("app/price.go", "package price\n\nfunc Price() {}\n")
	if out := o.bob.ok("doc", "show", "price"); strings.Contains(out, "[") {
		t.Errorf("he has it now: %s", out)
	}
	if out, code := o.bob.run("doc", "show", "nothing like it"); code != 4 {
		t.Errorf("%d %s", code, out)
	}
}

func TestMappingFromASandbox(t *testing.T) {
	o := newOffice(t)
	o.join()
	o.ann.file("app/price.go", "package price\n\nfunc Price() {}\n")
	db := filepath.Join(o.ann.home, ".memrc", "memrc.db")
	os.Chmod(db, 0o400)
	_, code := o.ann.run("doc", "save", "Wrong", "--map", "--body", "`app/gone.go`")
	out := o.ann.ok("doc", "save", "Prices", "--map", "--body", "`price.go` has `Price()`.")
	os.Chmod(db, 0o600)
	if code == 0 || !strings.Contains(out, "once this sandbox is done") {
		t.Fatalf("%d %q", code, out)
	}
	o.ann.says("s", "thanks")
	if out := o.bob.ok("doc"); out != "map  Prices (Ann) [your code doesn't have this change]\n" {
		o.bob.begins("s1")
		if out = o.bob.ok("doc"); out != "map  Prices (Ann) [your code doesn't have this change]\n" {
			t.Errorf("%q", out)
		}
	}
}
