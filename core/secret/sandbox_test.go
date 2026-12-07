package secret

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/inbox"
)

func TestSavingAKeyFromASandbox(t *testing.T) {
	ctx, top := context.Background(), t.TempDir()
	t.Setenv("HOME", top)
	t.Setenv("MEMRC_INBOX", filepath.Join(top, "inbox"))
	path := filepath.Join(top, "memrc.db")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	out := New(d)
	key := "sk-" + strings.Repeat("aB3", 10)
	if g, err := out.Guess(ctx, "here: "+key, "codex"); err != nil || len(g) != 1 || g[0].ID != 1 {
		t.Fatalf("%v, %v", g, err)
	}
	os.Chmod(path, 0o400)
	ro, err := db.Open(path)
	os.Chmod(path, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	in, by := New(ro), By{Agent: "codex", Project: "app", Note: "to send texts"}
	if _, err := in.Save(ctx, "SMS", []Input{{Name: "KEY", Value: []byte(key)}}, by); !errors.Is(err, ErrValueInSandbox) {
		t.Errorf("a value left the sandbox: %v", err)
	}
	if _, err := in.Save(ctx, "SMS", []Input{{Name: "KEY", Guess: 9}}, by); !errors.Is(err, ErrNoGuess) {
		t.Errorf("there's no k9: %v", err)
	}
	if x, err := in.Save(ctx, "SMS", []Input{{Name: "KEY", Guess: 1}, {Name: "URL", Plain: "https://example.com"}}, by); err != nil || len(x.Params) != 2 {
		t.Fatalf("%+v, %v", x, err)
	}
	if err := inbox.Each(os.Getenv("MEMRC_INBOX"), func(b []byte) error {
		if strings.Contains(string(b), key) {
			t.Error("the key is in the note")
		}
		return out.Take(ctx, b)
	}); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := out.Lend(ctx, "SMS", "KEY", func(v []byte) error { got = string(v); return nil }); err != nil || got != key {
		t.Errorf("it didn't arrive: %v", err)
	}
	if u, _ := out.Trace(ctx, "SMS"); len(u) != 1 || u[0].Agent != "codex" || u[0].Project != "app" {
		t.Errorf("got %+v", u)
	}
}
