// Package text has the small amount of language handling memrc needs.
package text

import (
	"regexp"
	"strings"
	"unicode"
)

// Tokens splits text into searchable pieces. Words stay whole, and snake_case
// counts both whole and in parts. Chinese and its neighbours have no spaces, so
// every two characters in a row make a piece.
func Tokens(s string) []string {
	var out []string
	var run []rune
	wide := false
	flush := func() {
		if wide {
			out = append(out, pairs(run)...)
		} else {
			out = append(out, words(string(run))...)
		}
		run = run[:0]
	}
	for _, r := range strings.ToLower(s) {
		w := isWide(r)
		if len(run) > 0 && w != wide {
			flush()
		}
		if w || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) {
			run, wide = append(run, r), w
			continue
		}
		flush()
	}
	flush()
	return out
}

func pairs(run []rune) []string {
	if len(run) == 1 {
		return []string{string(run)}
	}
	var out []string
	for i := 0; i+1 < len(run); i++ {
		out = append(out, string(run[i:i+2]))
	}
	return out
}

func words(run string) []string {
	parts := strings.FieldsFunc(run, func(r rune) bool { return r == '_' })
	if len(parts) < 2 {
		return parts
	}
	return append([]string{strings.Join(parts, "")}, parts...)
}

// Wide is true for Chinese and its neighbours.
func Wide(r rune) bool { return isWide(r) }

func isWide(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Estimate guesses how many tokens a model will see.
func Estimate(s string) int {
	wide, other := 0, 0
	for _, r := range s {
		if isWide(r) || r >= 0xFF00 && r <= 0xFFEF || r >= 0x3000 && r <= 0x303F {
			wide++
		} else {
			other++
		}
	}
	return wide + (other+3)/4
}

// Overlap says how much of two texts is the same, from 0 to 1.
func Overlap(a, b string) float64 {
	left, right := set(Tokens(a)), set(Tokens(b))
	shared := 0
	for t := range left {
		if right[t] {
			shared++
		}
	}
	all := len(left) + len(right) - shared
	if all == 0 {
		return 0
	}
	return float64(shared) / float64(all)
}

func set(tokens []string) map[string]bool {
	m := make(map[string]bool, len(tokens))
	for _, t := range tokens {
		m[t] = true
	}
	return m
}

// knownKeys matches keys with a recognisable shape. Long random strings don't
// count on their own: most of those are hashes and IDs.
var knownKeys = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_\w{40,}|` +
	`AKIA[A-Z0-9]{16}|LTAI[A-Za-z0-9]{16,}|AKID[A-Za-z0-9]{20,}|xox[abp]-[\w-]{20,}|AIza[\w-]{30,}|` +
	`glpat-[\w-]{20,}|hf_[A-Za-z0-9]{30,}|npm_[A-Za-z0-9]{36}|` +
	`eyJ[\w-]{15,}\.[\w-]{15,}\.[\w-]{10,})|` +
	// A private key runs to its last line, or to the end if that was cut off.
	`-----BEGIN [A-Z ]*PRIVATE KEY-----(?s:.*?)(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`)

// HasKey reports whether s contains something that is almost certainly a key.
func HasKey(s string) bool { return knownKeys.MatchString(s) }

// Keys lists everything HasKey would find.
func Keys(s string) []string { return knownKeys.FindAllString(s, -1) }

// HideKeys replaces anything HasKey would find.
func HideKeys(s string) string { return knownKeys.ReplaceAllString(s, "***") }

// Clip shortens s to at most n characters.
func Clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// OneLine squeezes every run of whitespace and control characters to a space.
func OneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
}
