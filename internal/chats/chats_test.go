package chats

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReadsCompressedConversations(t *testing.T) {
	line := []byte(`{"type":"user","message":{"role":"user","content":"hello there"},"timestamp":"2026-01-02T03:04:05Z"}` + "\n")
	n := len(line)
	packed := append([]byte{0x28, 0xb5, 0x2f, 0xfd, 0x20, byte(n), byte(n<<3 | 1), byte(n >> 5), 0}, line...) // one stored block
	path := filepath.Join(t.TempDir(), "a.jsonl.zst")
	if err := os.WriteFile(path, packed, 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	f := File{"claude", path, int64(len(packed))}
	read := func() error {
		_, err := Read(context.Background(), f, 0, func(m Message) error { got = append(got, m.Text); return nil })
		return err
	}
	if err := read(); err != nil || len(got) != 1 || got[0] != "hello there" {
		t.Errorf("got %q, %v", got, err)
	}
	os.WriteFile(path, packed[:20], 0o600)
	if err := read(); err == nil {
		t.Error("half a file was fine")
	}
}
