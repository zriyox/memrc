package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
)

// ErrNotForUs means something was locked for someone else.
var ErrNotForUs = errors.New("this key is locked, and not for this computer")

// Identity is how others lock something so only this computer can open it.
type Identity struct{ private *ecdh.PrivateKey }

// NewIdentity makes one.
func NewIdentity() (Identity, error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	return Identity{k}, err
}

// LoadIdentity reads what Secret returned.
func LoadIdentity(secret []byte) (Identity, error) {
	k, err := ecdh.X25519().NewPrivateKey(secret)
	return Identity{k}, err
}

// Secret is the part that stays here.
func (i Identity) Secret() []byte { return i.private.Bytes() }

// Public is the part everyone may know.
func (i Identity) Public() []byte { return i.private.PublicKey().Bytes() }

// Print is a short way to compare public keys, over the phone if need be.
func Print(public []byte) string {
	sum := sha256.Sum256(append([]byte("memrc identity\n"), public...))
	s := base32.StdEncoding.EncodeToString(sum[:5])
	return s[:4] + "-" + s[4:]
}

// SealTo locks a value for whoever has a public key.
func SealTo(public, value []byte, bind string) ([]byte, error) {
	to, err := ecdh.X25519().NewPublicKey(public)
	if err != nil {
		return nil, err
	}
	once, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	a, err := between(once, to, once.PublicKey().Bytes(), public)
	if err != nil {
		return nil, err
	}
	return append(once.PublicKey().Bytes(), seal(a, value, bind)...), nil
}

// Open unlocks what was locked for us.
func (i Identity) Open(sealed []byte, bind string) ([]byte, error) {
	size := len(i.Public())
	if len(sealed) < size {
		return nil, ErrNotForUs
	}
	from, err := ecdh.X25519().NewPublicKey(sealed[:size])
	if err != nil {
		return nil, ErrNotForUs
	}
	a, err := between(i.private, from, sealed[:size], i.Public())
	if err != nil {
		return nil, err
	}
	value, err := unseal(a, sealed[size:], bind)
	if err != nil {
		return nil, ErrNotForUs
	}
	return value, nil
}

// between is the lock only these two can make.
func between(mine *ecdh.PrivateKey, theirs *ecdh.PublicKey, once, to []byte) (cipher.AEAD, error) {
	shared, err := mine.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, shared, bytes.Join([][]byte{once, to}, nil), "memrc share", keySize)
	if err != nil {
		return nil, err
	}
	return gcm(key)
}

// Ring locks what everyone who works on a repository may use.
type Ring struct{ key []byte }

// NewRing makes one.
func NewRing() Ring {
	k := make([]byte, keySize)
	rand.Read(k)
	return Ring{k}
}

// Seal locks a value.
func (r Ring) Seal(value []byte, bind string) ([]byte, error) {
	a, err := gcm(r.key)
	if err != nil {
		return nil, err
	}
	return seal(a, value, bind), nil
}

// Open unlocks one.
func (r Ring) Open(sealed []byte, bind string) ([]byte, error) {
	a, err := gcm(r.key)
	if err != nil {
		return nil, err
	}
	return unseal(a, sealed, bind)
}

// For locks the ring itself, for whoever has a public key.
func (r Ring) For(public []byte, bind string) ([]byte, error) { return SealTo(public, r.key, bind) }

// Ring opens one that was locked for us.
func (i Identity) Ring(sealed []byte, bind string) (Ring, error) {
	key, err := i.Open(sealed, bind)
	if err == nil && len(key) != keySize {
		err = ErrTampered
	}
	return Ring{key}, err
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func seal(a cipher.AEAD, value []byte, bind string) []byte {
	out := make([]byte, 1+a.NonceSize(), 1+a.NonceSize()+len(value)+a.Overhead())
	out[0] = version
	rand.Read(out[1:])
	return a.Seal(out, out[1:], value, []byte(bind))
}

func unseal(a cipher.AEAD, sealed []byte, bind string) ([]byte, error) {
	head := 1 + a.NonceSize()
	if len(sealed) < head || sealed[0] != version {
		return nil, ErrTampered
	}
	value, err := a.Open(nil, sealed[1:head], sealed[head:], []byte(bind))
	if err != nil {
		return nil, ErrTampered
	}
	return value, nil
}
