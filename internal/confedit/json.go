// Package confedit changes a few values in someone's settings file and leaves
// every other byte alone: comments, order, spacing and all.
package confedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrUnreadable means the file isn't what we expected, so we won't guess.
var ErrUnreadable = errors.New("can't make sense of this settings file, so it was left alone")

// JSON is a JSON file being edited.
type JSON struct {
	src  []byte
	root *node
}

// node is a value and where it sits in the source.
type node struct {
	start, end int
	kind       byte // '{', '[' or 'v' for anything else
	keys       []string
	keyAt      []int // where each key starts
	items      []*node
}

// ParseJSON reads a file whose top level is an object. An empty file counts as
// an empty object.
func ParseJSON(src []byte) (*JSON, error) {
	if len(bytes.TrimSpace(src)) == 0 {
		src = []byte("{}\n")
	}
	if !json.Valid(src) {
		return nil, fmt.Errorf("%w (it isn't valid JSON)", ErrUnreadable)
	}
	p := parser{src: src}
	root, err := p.value()
	if err != nil {
		return nil, err
	}
	if root.kind != '{' {
		return nil, fmt.Errorf("%w (it isn't a JSON object)", ErrUnreadable)
	}
	return &JSON{src, root}, nil
}

// Bytes is the file as it is now.
func (j *JSON) Bytes() []byte { return j.src }

// Get returns the raw value at a path of keys.
func (j *JSON) Get(path ...string) (json.RawMessage, bool) {
	n := j.find(path)
	if n == nil {
		return nil, false
	}
	return json.RawMessage(j.src[n.start:n.end]), true
}

// Items returns the raw elements of the array at path.
func (j *JSON) Items(path ...string) ([]json.RawMessage, error) {
	n := j.find(path)
	if n == nil {
		return nil, nil
	}
	if n.kind != '[' {
		return nil, fmt.Errorf("%w (%s isn't a list)", ErrUnreadable, strings.Join(path, "."))
	}
	var out []json.RawMessage
	for _, item := range n.items {
		out = append(out, json.RawMessage(j.src[item.start:item.end]))
	}
	return out, nil
}

// Set gives a key a value, adding it and any objects on the way if needed.
func (j *JSON) Set(value any, path ...string) error {
	if n := j.find(path); n != nil {
		text, err := j.format(value, j.depth(n.start))
		if err != nil {
			return err
		}
		return j.splice(n.start, n.end, text)
	}
	parent := j.find(path[:len(path)-1])
	if parent == nil {
		if err := j.Set(map[string]any{}, path[:len(path)-1]...); err != nil {
			return err
		}
		parent = j.find(path[:len(path)-1])
	}
	if parent.kind != '{' {
		return fmt.Errorf("%w (%s isn't an object)", ErrUnreadable, strings.Join(path[:len(path)-1], "."))
	}
	key, _ := json.Marshal(path[len(path)-1])
	return j.insert(parent, value, string(key)+": ")
}

// Unset removes a key.
func (j *JSON) Unset(path ...string) error {
	parent := j.find(path[:len(path)-1])
	if parent == nil || parent.kind != '{' {
		return nil
	}
	for i, k := range parent.keys {
		if k == path[len(path)-1] {
			return j.remove(parent, i)
		}
	}
	return nil
}

// Append adds a value to the end of the array at path, creating it if needed.
func (j *JSON) Append(value any, path ...string) error {
	n := j.find(path)
	if n == nil {
		return j.Set([]any{value}, path...)
	}
	if n.kind != '[' {
		return fmt.Errorf("%w (%s isn't a list)", ErrUnreadable, strings.Join(path, "."))
	}
	return j.insert(n, value, "")
}

// RemoveItem takes element i out of the array at path.
func (j *JSON) RemoveItem(i int, path ...string) error {
	n, err := j.list(i, path)
	if err != nil {
		return err
	}
	return j.remove(n, i)
}

// ReplaceItem puts something else in place of element i.
func (j *JSON) ReplaceItem(i int, value any, path ...string) error {
	list, err := j.list(i, path)
	if err != nil {
		return err
	}
	n := list.items[i]
	text, err := j.format(value, j.depth(n.start))
	if err != nil {
		return err
	}
	return j.splice(n.start, n.end, text)
}

// list finds the array at path, which has to have an element i.
func (j *JSON) list(i int, path []string) (*node, error) {
	n := j.find(path)
	if n == nil || n.kind != '[' || i < 0 || i >= len(n.items) {
		return nil, fmt.Errorf("%w (%s has no item %d)", ErrUnreadable, strings.Join(path, "."), i)
	}
	return n, nil
}

func (j *JSON) find(path []string) *node {
	n := j.root
	for _, key := range path {
		var next *node
		for i, k := range n.keys {
			if k == key {
				next = n.items[i]
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// insert adds a value at the end of an object or array, spaced like the ones
// already there.
func (j *JSON) insert(parent *node, value any, key string) error {
	if len(parent.items) == 0 {
		outer := j.depth(parent.start)
		inner := outer + j.unit()
		text, err := j.format(value, inner)
		if err != nil {
			return err
		}
		return j.splice(parent.start+1, parent.end-1, "\n"+inner+key+text+"\n"+outer)
	}
	first := j.startOf(parent, 0)
	gap := string(j.src[parent.start+1 : first])
	if !strings.Contains(gap, "\n") {
		gap = " "
	}
	text, err := j.format(value, gap[strings.LastIndex(gap, "\n")+1:])
	if err != nil {
		return err
	}
	last := parent.items[len(parent.items)-1].end
	return j.splice(last, last, ","+gap+key+text)
}

func (j *JSON) remove(parent *node, i int) error {
	last := len(parent.items) - 1
	switch {
	case last == 0:
		return j.splice(parent.start+1, parent.end-1, "")
	case i == last:
		return j.splice(parent.items[i-1].end, parent.items[i].end, "")
	}
	return j.splice(j.startOf(parent, i), j.startOf(parent, i+1), "")
}

// startOf is where element i starts, counting its key if it has one.
func (j *JSON) startOf(parent *node, i int) int {
	if parent.kind == '{' {
		return parent.keyAt[i]
	}
	return parent.items[i].start
}

func (j *JSON) splice(from, to int, text string) error {
	next := append(append(append([]byte{}, j.src[:from]...), text...), j.src[to:]...)
	again, err := ParseJSON(next)
	if err != nil {
		return err
	}
	*j = *again
	return nil
}

// depth is the indentation of the line that holds position at.
func (j *JSON) depth(at int) string {
	line := j.src[bytes.LastIndexByte(j.src[:at], '\n')+1 : at]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

// unit is one step of indentation, going by the first key in the file.
func (j *JSON) unit() string {
	if len(j.root.keyAt) > 0 {
		if d := j.depth(j.root.keyAt[0]); d != "" {
			return d
		}
	}
	return "  "
}

func (j *JSON) format(value any, indent string) (string, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent(indent, j.unit())
	if err := e.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}
