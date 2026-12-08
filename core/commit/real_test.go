package commit

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOnlyCodeThatIsThere(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	os.MkdirAll(filepath.Join(dir, "src", "auth"), 0o755)
	os.WriteFile(filepath.Join(dir, "src", "auth", "login.ts"), []byte("export function login() { relogin() }"), 0o644)
	for text, want := range map[string]error{
		"`src/auth/login.ts` has `login()`":              nil,
		"`src/auth/login.ts:1` has `auth.login()`":       nil,
		"see auth/login.ts":                              nil,
		"`login.ts`, and `config.yaml` isn't a path":     nil,
		"it signs people in":                             ErrNoFiles,
		"`src/auth/logout.ts`":                           ErrNotReal,
		"`src/auth/login.ts` has `logout()`":             ErrNotReal,
		"`src/auth/login.ts` has `auth.login(a, b = 1)`": nil,
		"`src/auth/login.ts` has `logout(a)`":            ErrNotReal,
		"`src/auth/login.ts` has `log()`":                ErrNotReal,
		"`src/auth/login.ts` and `src/pay/pay.ts`":       ErrNotReal,
		"`src/auth/login.ts` and `../../etc/passwd.db`":  nil, // starts with dots, so it isn't a path of ours
	} {
		if err := Real(context.Background(), dir, text); !errors.Is(err, want) || want == nil && err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}
