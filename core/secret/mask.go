package secret

import (
	"bytes"
	"io"
	"sync"
)

// minMask is the shortest value worth hiding. Blanking out every "1" would ruin
// the output and protect nothing.
const minMask = 4

// masker hides values in what passes through it, even when one arrives in
// pieces. It holds back only what might be the start of a value.
type masker struct {
	mu     sync.Mutex
	to     io.Writer
	values [][]byte
	held   []byte
}

func newMasker(to io.Writer, values [][]byte) *masker {
	m := &masker{to: to}
	for _, v := range values {
		if len(v) >= minMask {
			m.values = append(m.values, v)
		}
	}
	return m
}

func (m *masker) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held = append(m.held, p...)
	var out []byte
	for len(m.held) > 0 {
		at, n := m.next()
		if n == 0 {
			break
		}
		out = append(append(out, m.held[:at]...), "***"...)
		m.held = m.held[at+n:]
	}
	keep := m.unsure()
	out = append(out, m.held[:len(m.held)-keep]...)
	m.held = append([]byte{}, m.held[len(m.held)-keep:]...)
	if _, err := m.to.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// next finds the first value, and the longest one if several start there.
func (m *masker) next() (at, n int) {
	at = -1
	for _, v := range m.values {
		i := bytes.Index(m.held, v)
		if i >= 0 && (at < 0 || i < at || i == at && len(v) > n) {
			at, n = i, len(v)
		}
	}
	return at, n
}

// unsure is how many bytes at the end could be the start of a value.
func (m *masker) unsure() int {
	most := 0
	for _, v := range m.values {
		for n := min(len(v)-1, len(m.held)); n > most; n-- {
			if bytes.HasSuffix(m.held, v[:n]) {
				most = n
			}
		}
	}
	return most
}

// Close lets go of what was held back.
func (m *masker) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, err := m.to.Write(m.held)
	m.held = nil
	return err
}
