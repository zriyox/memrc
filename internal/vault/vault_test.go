package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T) (*Vault, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "deep", "key")
	v, err := Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	return v, path
}

func TestOnlyTheRightKeyInTheRightPlaceOpens(t *testing.T) {
	v, path := load(t)
	sealed := v.Seal([]byte("value"), "a|X")
	again, _ := Load(path, false)
	if got, err := again.Open(sealed, "a|X"); err != nil || string(got) != "value" {
		t.Fatalf("%q, %v", got, err)
	}
	if bytes.Equal(sealed, v.Seal([]byte("value"), "a|X")) {
		t.Error("the same value looks the same twice")
	}
	other, _ := load(t)
	changed := append([]byte{}, sealed...)
	changed[len(changed)-1] ^= 1
	for name, try := range map[string]func() ([]byte, error){
		"changed":   func() ([]byte, error) { return v.Open(changed, "a|X") },
		"moved":     func() ([]byte, error) { return v.Open(sealed, "b|X") },
		"other key": func() ([]byte, error) { return other.Open(sealed, "a|X") },
		"cut short": func() ([]byte, error) { return v.Open(sealed[:5], "a|X") },
		"empty":     func() ([]byte, error) { return v.Open(nil, "a|X") },
	} {
		if got, err := try(); !errors.Is(err, ErrTampered) || got != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestFingerprint(t *testing.T) {
	v, _ := load(t)
	other, _ := load(t)
	a := v.Fingerprint([]byte("x"))
	if !bytes.Equal(a, v.Fingerprint([]byte("x"))) || bytes.Equal(a, v.Fingerprint([]byte("y"))) || bytes.Equal(a, other.Fingerprint([]byte("x"))) {
		t.Error("fingerprints don't tell values apart")
	}
}

func TestRecovery(t *testing.T) {
	v, path := load(t)
	sealed, code := v.Seal([]byte("value"), "b"), v.RecoveryCode()
	if _, err := Restore(path, code); err == nil {
		t.Error("overwrote a key that was there")
	}
	os.Remove(path)
	if _, err := Load(path, false); !errors.Is(err, ErrNoKey) {
		t.Errorf("got %v", err)
	}
	back, err := Restore(path, " "+strings.ToLower(code)+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := back.Open(sealed, "b"); err != nil || string(got) != "value" {
		t.Errorf("%q, %v", got, err)
	}
	flip := byte('A')
	if code[0] == flip {
		flip = 'B'
	}
	for _, bad := range []string{"", "hello", code[:len(code)-1], string(flip) + code[1:]} {
		if _, err := FromCode(bad); !errors.Is(err, ErrBadCode) {
			t.Errorf("%q gave %v", bad, err)
		}
	}
}

func TestLooseKeyFileIsRefused(t *testing.T) {
	_, path := load(t)
	os.Chmod(path, 0o644)
	if _, err := Load(path, true); !errors.Is(err, ErrLoose) {
		t.Errorf("got %v", err)
	}
}
