// Package vault encrypts keys. Everything it uses is in Go's standard library.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	keySize = 32
	version = 1
)

var (
	// ErrNoKey means the file that unlocks everything isn't there.
	ErrNoKey = errors.New("the file that unlocks your keys is missing. If you have a recovery code: memrc key import")
	// ErrLoose means other people on this computer could read that file.
	ErrLoose = errors.New("other people can read the file that unlocks your keys")
	// ErrTampered means a value was changed, moved, or locked with another key.
	ErrTampered = errors.New("this key can't be unlocked: it was changed, or it belongs to another computer")
	// ErrBadCode means that isn't a recovery code.
	ErrBadCode = errors.New("that isn't a memrc recovery code")
)

// Vault locks and unlocks values.
type Vault struct {
	master []byte
	aead   cipher.AEAD
	mac    []byte
}

// Load reads the master key. With create, it makes one if there isn't any yet.
func Load(path string, create bool) (*Vault, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if !create {
			return nil, ErrNoKey
		}
		master := make([]byte, keySize)
		rand.Read(master)
		if err := save(path, master); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		info, err = os.Stat(path) // someone else may have been first
	}
	if err != nil {
		return nil, err
	}
	if loose(info) {
		return nil, fmt.Errorf("%w. Fix it with: chmod 600 %q", ErrLoose, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	master, err := decode(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return open(master)
}

func open(master []byte) (*Vault, error) {
	enc, err := hkdf.Key(sha256.New, master, nil, "memrc values", keySize)
	if err != nil {
		return nil, err
	}
	mac, err := hkdf.Key(sha256.New, master, nil, "memrc fingerprints", keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Vault{master, aead, mac}, nil
}

// Seal locks a value. bind says what it belongs to; Open only works with the
// same one, so a value copied to another entry is useless there.
func (v *Vault) Seal(value []byte, bind string) []byte {
	out := make([]byte, 1+v.aead.NonceSize(), 1+v.aead.NonceSize()+len(value)+v.aead.Overhead())
	out[0] = version
	rand.Read(out[1:])
	return v.aead.Seal(out, out[1:], value, []byte(bind))
}

// Open unlocks a value.
func (v *Vault) Open(sealed []byte, bind string) ([]byte, error) {
	head := 1 + v.aead.NonceSize()
	if len(sealed) < head || sealed[0] != version {
		return nil, ErrTampered
	}
	value, err := v.aead.Open(nil, sealed[1:head], sealed[head:], []byte(bind))
	if err != nil {
		return nil, ErrTampered
	}
	return value, nil
}

// Fingerprint is the same for the same value, and can't be turned back into it.
func (v *Vault) Fingerprint(value []byte) []byte {
	h := hmac.New(sha256.New, v.mac)
	h.Write(value)
	return h.Sum(nil)
}

// RecoveryCode is the master key, written so a person can copy it.
func (v *Vault) RecoveryCode() string { return encode(v.master) }

// Restore puts a recovery code's master key in place. It won't overwrite one.
func Restore(path, code string) (*Vault, error) {
	master, err := decode(code)
	if err != nil {
		return nil, err
	}
	if err := save(path, master); err != nil {
		return nil, err
	}
	return Load(path, false)
}

// FromCode opens a vault from a recovery code without saving it, to see whether
// it's the right one.
func FromCode(code string) (*Vault, error) {
	master, err := decode(code)
	if err != nil {
		return nil, err
	}
	return open(master)
}

func save(path string, master []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Written elsewhere first and then linked, so nobody ever reads half a key,
	// and a key that's already there is never replaced.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".key-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(encode(master) + "\n")
	if err := errors.Join(err, tmp.Chmod(0o600), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Link(tmp.Name(), path)
}

var alphabet = base32.StdEncoding.WithPadding(base32.NoPadding)

// encode adds four check bytes and breaks the result into groups of five.
func encode(master []byte) string {
	sum := sha256.Sum256(master)
	plain := alphabet.EncodeToString(append(append([]byte{}, master...), sum[:4]...))
	var groups []string
	for len(plain) > 5 {
		groups, plain = append(groups, plain[:5]), plain[5:]
	}
	return strings.Join(append(groups, plain), "-")
}

func decode(code string) ([]byte, error) {
	plain := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(code))
	raw, err := alphabet.DecodeString(plain)
	if err != nil || len(raw) != keySize+4 {
		return nil, ErrBadCode
	}
	sum := sha256.Sum256(raw[:keySize])
	if string(sum[:4]) != string(raw[keySize:]) {
		return nil, ErrBadCode
	}
	return raw[:keySize], nil
}
