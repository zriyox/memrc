// Package keys spots passwords and API keys in what people type.
package keys

import (
	"math"
	"regexp"
	"strings"

	"github.com/zriyox/memrc/internal/text"
)

// most is how many one message can have before it's more likely a pasted log.
const most = 8

var (
	// "token: X", "密钥：X"
	named = regexp.MustCompile("(?i)(?:密钥|秘钥|令牌|secret|token|api[_ -]?key|access[_ -]?key|credential)s?" +
		"[\\w-]*[`\"'”]?\\s*(?:是|为|就是|is|[:：=]|=>)\\s*[`\"'“]?([^\\s`\"'“”，。；、,;()（）<>{}\\[\\]]{6,})")
	// "password is", "密码：". What comes next can have nearly any character in it.
	password = regexp.MustCompile("(?i)(?:密码|口令|password|passwd|passcode|\\bpwd)s?[\\w-]*[`\"'”]?\\s*(?:就是|是|为|is\\b|=>|[:：=])\\s*")
	next     = regexp.MustCompile(`[,;&][A-Za-z_]\w*[:=]`) // another setting right after it
	// postgres://user:X@host
	inURL = regexp.MustCompile(`[a-z][a-z0-9+.-]*://[^\s:/@"']*:([^\s@/"']{6,})@[^\s"']+`)

	path = regexp.MustCompile(`^(?:https?:|\.{0,2}/|~|www\.|[A-Za-z]:\\)`)
	code = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)+(?:\(.*)?$|^[A-Za-z_$][\w$.]*\([^()]*\)?;?$`) // obj.field, call()
	file = regexp.MustCompile(`\.(?:go|java|ts|js|vue|py|md|json|ya?ml|toml|sh|com|cn|net|org|io|html?)$`)
	env  = regexp.MustCompile(`^(?:\$\{?[A-Z_]|[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$|process\.env|os\.)`)
)

// Find lists the keys in a message, each once.
func Find(message string) []string {
	out := find(message)
	if len(out) > most {
		return nil
	}
	return out
}

func find(message string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(v string) {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, v := range text.Keys(message) {
		add(v)
	}
	rest := text.HideKeys(message)
	for _, m := range password.FindAllStringIndex(rest, -1) {
		if v := passwordAt(rest, m[0], m[1]); random(v) {
			add(v)
		}
	}
	for _, re := range []*regexp.Regexp{inURL, named} {
		for _, m := range re.FindAllStringSubmatch(rest, -1) {
			if v := strings.TrimRight(m[1], ".:!?…`"); random(v) {
				add(v)
			}
		}
	}
	return out
}

// passwordAt reads the password at s[i:]. Its label starts at label.
func passwordAt(s string, label, i int) string {
	v := s[i:]
	if v == "" {
		return ""
	}
	line := s[strings.LastIndexByte(s[:label], '\n')+1 : i]
	if strings.IndexByte("`\"'", v[0]) >= 0 {
		if end := strings.IndexAny(v[1:], v[:1]+"\n"); end >= 0 && v[1+end] == v[0] {
			return v[1 : 1+end]
		}
		v = v[1:]
	}
	tail := ""
	if end := strings.IndexFunc(v, outside); end >= 0 {
		v, tail = v[:end], v[end:]
	}
	if m := next.FindStringIndex(v); m != nil {
		v = v[:m[0]]
	}
	tail, _, _ = strings.Cut(tail, "\n")
	// "password: X" at the end of a line is X. In a sentence, "." is its end.
	if strings.TrimSpace(tail) != "" || !strings.ContainsAny(strings.TrimSpace(line)[max(0, len(strings.TrimSpace(line))-3):], ":：=") {
		v = strings.TrimRight(v, ".,;:!?")
	}
	for _, b := range []string{"()", "[]", "{}"} { // ones around it aren't in it
		if strings.HasSuffix(v, b[1:]) && strings.Count(line, b[:1]) > strings.Count(line, b[1:]) {
			v = v[:len(v)-1]
		}
	}
	return v
}

// outside says whether a character can't be part of a key.
func outside(r rune) bool { return r > 126 || r <= ' ' || strings.ContainsRune("`\"'", r) }

// Hide replaces every key in a message. It rather hides too much than leave the
// end of one behind.
func Hide(message string) string {
	s := text.HideKeys(message)
	for _, v := range find(message) {
		for from := 0; ; {
			i := strings.Index(s[from:], v)
			if i < 0 {
				break
			}
			l, r := from+i, from+i+len(v)
			for l > 0 && !outside(rune(s[l-1])) && strings.IndexByte(":=@/*", s[l-1]) < 0 {
				l--
			}
			for r < len(s) && !outside(rune(s[r])) && s[r] != '@' {
				r++
			}
			s = s[:l] + "***" + s[r:]
			from = l + 3
		}
	}
	return s
}

// random says whether v looks made up rather than written. Real words, code and
// file names after "token:" are far more common than keys.
func random(v string) bool {
	if len(v) < 6 || strings.IndexByte("<{[($", v[0]) >= 0 || strings.Contains(v, "***") || path.MatchString(v) || file.MatchString(v) || env.MatchString(v) || code.MatchString(v) {
		return false
	}
	var letters, digits int
	for _, r := range v {
		switch {
		case r > 127:
			return false
		case r >= '0' && r <= '9':
			digits++
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			letters++
		}
	}
	return letters > 0 && digits > 0 && entropy(v) >= 2.5
}

func entropy(s string) float64 {
	count := map[rune]float64{}
	for _, r := range s {
		count[r]++
	}
	total, n := 0.0, float64(len(s))
	for _, c := range count {
		total -= c / n * math.Log2(c/n)
	}
	return total
}
