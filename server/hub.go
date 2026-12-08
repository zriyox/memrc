package server

import "sync"

// hub knows who's on the line.
type hub struct {
	mu    sync.Mutex
	lines map[*line]bool
}

type line struct {
	member string
	repos  map[string]bool
	ring   chan struct{} // holds one: two changes need only one look
}

func (h *hub) join(member string, repos []string) *line {
	l := &line{member: member, repos: map[string]bool{"": true}, ring: make(chan struct{}, 1)}
	for _, r := range repos {
		l.repos[r] = true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lines == nil {
		h.lines = map[*line]bool{}
	}
	if !h.has(member) {
		h.ring("") // they're online now
	}
	h.lines[l] = true
	return l
}

func (h *hub) leave(l *line) {
	h.mu.Lock()
	defer h.mu.Unlock()
	was := h.lines[l]
	delete(h.lines, l)
	if was && !h.has(l.member) {
		h.ring("")
	}
}

// has is true for someone who's on the line.
func (h *hub) has(member string) bool {
	for l := range h.lines {
		if l.member == member {
			return true
		}
	}
	return false
}

// changed tells everyone who may see a repository.
func (h *hub) changed(repo string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ring(repo)
}

func (h *hub) ring(repo string) {
	for l := range h.lines {
		if l.repos[repo] {
			select {
			case l.ring <- struct{}{}:
			default:
			}
		}
	}
}

// drop hangs up on someone.
func (h *hub) drop(member string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for l := range h.lines {
		if l.member == member {
			delete(h.lines, l)
			close(l.ring)
		}
	}
}

func (h *hub) online() map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]bool{}
	for l := range h.lines {
		out[l.member] = true
	}
	return out
}
