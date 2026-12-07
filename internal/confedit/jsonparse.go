package confedit

import (
	"encoding/json"
	"fmt"
)

// parser finds where things are in JSON that is already known to be valid.
type parser struct {
	src []byte
	at  int
}

func (p *parser) space() {
	for p.at < len(p.src) {
		switch p.src[p.at] {
		case ' ', '\t', '\r', '\n':
			p.at++
		default:
			return
		}
	}
}

func (p *parser) value() (*node, error) {
	p.space()
	n := &node{start: p.at, kind: 'v'}
	var err error
	switch p.src[p.at] {
	case '{', '[':
		n.kind = p.src[p.at]
		err = p.container(n)
	case '"':
		p.skipString()
	default:
		for p.at < len(p.src) && !isEnd(p.src[p.at]) {
			p.at++
		}
	}
	n.end = p.at
	return n, err
}

func (p *parser) container(n *node) error {
	closing := byte('}')
	if n.kind == '[' {
		closing = ']'
	}
	p.at++
	seen := map[string]bool{}
	for {
		p.space()
		switch p.src[p.at] {
		case closing:
			p.at++
			return nil
		case ',':
			p.at++
			continue
		}
		if n.kind == '{' {
			key, err := p.key(n)
			if err != nil {
				return err
			}
			if seen[key] {
				return fmt.Errorf("%w (%q appears twice)", ErrUnreadable, key)
			}
			seen[key] = true
		}
		item, err := p.value()
		if err != nil {
			return err
		}
		n.items = append(n.items, item)
	}
}

func (p *parser) key(n *node) (string, error) {
	start := p.at
	p.skipString()
	var key string
	if err := json.Unmarshal(p.src[start:p.at], &key); err != nil {
		return "", err
	}
	n.keys, n.keyAt = append(n.keys, key), append(n.keyAt, start)
	p.space()
	p.at++ // the colon
	return key, nil
}

func (p *parser) skipString() {
	for p.at++; p.src[p.at] != '"'; p.at++ {
		if p.src[p.at] == '\\' {
			p.at++
		}
	}
	p.at++
}

func isEnd(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', ',', '}', ']':
		return true
	}
	return false
}
