package vault

import (
	"bytes"
	"errors"
	"testing"
)

func TestOnlyTheOneItIsForCanOpenIt(t *testing.T) {
	ann, _ := NewIdentity()
	bob, _ := NewIdentity()
	ring := NewRing()
	locked, err := ring.Seal([]byte("pa55word"), "key 1")
	if err != nil || bytes.Contains(locked, []byte("pa55")) {
		t.Fatalf("%v", err)
	}
	forAnn, err := ring.For(ann.Public(), "repo 1")
	if err != nil {
		t.Fatal(err)
	}
	same, err := LoadIdentity(ann.Secret())
	if err != nil {
		t.Fatal(err)
	}
	hers, err := same.Ring(forAnn, "repo 1")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := hers.Open(locked, "key 1"); err != nil || string(v) != "pa55word" {
		t.Errorf("%q %v", v, err)
	}
	if _, err := bob.Ring(forAnn, "repo 1"); !errors.Is(err, ErrNotForUs) {
		t.Errorf("bob opened it: %v", err)
	}
	if _, err := ann.Ring(forAnn, "repo 2"); !errors.Is(err, ErrNotForUs) {
		t.Errorf("it was for another repository: %v", err)
	}
	if _, err := hers.Open(locked, "key 2"); !errors.Is(err, ErrTampered) {
		t.Errorf("it was for another key: %v", err)
	}
	if _, err := NewRing().Open(locked, "key 1"); !errors.Is(err, ErrTampered) {
		t.Errorf("another ring opened it: %v", err)
	}
	for i := range forAnn {
		for _, bit := range []byte{1, 0x80} { // X25519 itself ignores one of these
			bent := bytes.Clone(forAnn)
			bent[i] ^= bit
			if _, err := ann.Ring(bent, "repo 1"); err == nil {
				t.Errorf("byte %d can be changed", i)
			}
		}
	}
	for _, s := range [][]byte{nil, {}, forAnn[:20], forAnn[:33]} {
		if _, err := ann.Ring(s, "repo 1"); err == nil {
			t.Errorf("%d bytes were enough", len(s))
		}
	}
}

func TestLockingTheSameThingTwiceLooksDifferent(t *testing.T) {
	ann, _ := NewIdentity()
	ring := NewRing()
	a, _ := ring.Seal([]byte("x"), "k")
	b, _ := ring.Seal([]byte("x"), "k")
	c, _ := ring.For(ann.Public(), "k")
	d, _ := ring.For(ann.Public(), "k")
	if bytes.Equal(a, b) || bytes.Equal(c, d) {
		t.Error("someone watching could tell")
	}
	if len(Print(ann.Public())) != 9 {
		t.Error(Print(ann.Public()))
	}
}
