package update

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

var ctx = context.Background()

// release serves one, signed by the key that comes back.
func release(t *testing.T, version string, content []byte, sign func(ed25519.PrivateKey) []byte) Source {
	t.Helper()
	public, private, _ := ed25519.GenerateKey(nil)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	name := Package()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		asset := func(n string) map[string]any {
			return map[string]any{"name": n, "browser_download_url": srv.URL + "/" + n, "size": len(content)}
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": "v" + version, "body": "new things", "assets": []any{asset(name), asset(name + ".sig")}})
	})
	mux.HandleFunc("/"+name, func(w http.ResponseWriter, _ *http.Request) { w.Write(content) })
	mux.HandleFunc("/"+name+".sig", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(base64.StdEncoding.EncodeToString(sign(private)) + "\n"))
	})
	return Source{srv.URL + "/latest", public}
}

func TestOnlyWhatWasSignedGetsIn(t *testing.T) {
	content, name := []byte("the app"), Package()
	good := func(k ed25519.PrivateKey) []byte { return ed25519.Sign(k, Signed("0.2.0", name, content)) }
	for what, c := range map[string]struct {
		sign func(ed25519.PrivateKey) []byte
		want error
	}{
		"signed":                   {good, nil},
		"signed by someone else":   {func(ed25519.PrivateKey) []byte { _, k, _ := ed25519.GenerateKey(nil); return good(k) }, ErrUntrusted},
		"something else signed":    {func(k ed25519.PrivateKey) []byte { return ed25519.Sign(k, Signed("0.2.0", name, []byte("x"))) }, ErrUntrusted},
		"an older version, signed": {func(k ed25519.PrivateKey) []byte { return ed25519.Sign(k, Signed("0.1.0", name, content)) }, ErrUntrusted},
		"not signed":               {func(ed25519.PrivateKey) []byte { return nil }, ErrUntrusted},
	} {
		s := release(t, "0.2.0", content, c.sign)
		r, err := s.Latest(ctx)
		if err != nil || r.Version != "0.2.0" || r.Notes != "new things" {
			t.Fatalf("%s: %+v, %v", what, r, err)
		}
		path, err := s.Download(ctx, r, t.TempDir(), nil)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v", what, err)
		}
		if got, _ := os.ReadFile(path); c.want == nil && string(got) != "the app" {
			t.Errorf("%s: downloaded %q", what, got)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.2.0", "0.1.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.9.9", true}, {"0.1.0", "0.1.0", false}, {"0.1.0", "0.2.0", false}, {"", "0.1.0", false}, {"0.1.1", "0.1", true}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestInstallSwapsTheApp(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("there's only a Mac app")
	}
	dir := t.TempDir()
	build := func(at, words string) {
		os.MkdirAll(filepath.Join(at, "Contents"), 0o755)
		os.WriteFile(filepath.Join(at, "Contents", "Info.plist"), []byte(words), 0o644)
	}
	app, image := filepath.Join(dir, "Applications", "memrc.app"), filepath.Join(dir, "new.dmg")
	build(app, "old")
	build(filepath.Join(dir, "disk", "memrc.app"), "new")
	if out, err := exec.Command("hdiutil", "create", "-quiet", "-volname", "memrc", "-srcfolder", filepath.Join(dir, "disk"), image).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	read := func() string { b, _ := os.ReadFile(filepath.Join(app, "Contents", "Info.plist")); return string(b) }
	os.WriteFile(filepath.Join(dir, "bad.dmg"), []byte("not a disk"), 0o644)
	if err := Install(ctx, filepath.Join(dir, "bad.dmg"), app); err == nil || read() != "old" {
		t.Fatalf("a broken package: %v, app is %q", err, read())
	}
	if err := Install(ctx, image, app); err != nil || read() != "new" {
		t.Fatalf("got %v, app is %q", err, read())
	}
	if left, _ := os.ReadDir(filepath.Dir(app)); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
}
