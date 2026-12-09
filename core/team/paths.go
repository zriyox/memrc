package team

import (
	"regexp"
	"strings"

	"github.com/zriyox/memrc/internal/home"
)

// A user name ends where a path or a sentence would: 刘权 is a name, "，" isn't.
const nameChars = "[^\\\\/\\s\"'`，。、；：！？）」』】》,;]"

// Where a file is on someone's own computer. A Mac's /Users/Ann only counts at
// the start of a path, not inside an address like https://host/Users/12.
var (
	macHome     = regexp.MustCompile("(^|[^\\w./:-])/Users/" + nameChars + "+")
	windowsHome = regexp.MustCompile("(?i)\\b[a-z]:[\\\\/]+users(?:[\\\\/]+" + nameChars + "*)?")
)

// homeless writes paths on someone's own computer from their home folder on:
// ~/work/shop instead of /Users/Ann/work/shop. Colleagues can still follow it,
// and nobody's user name goes along with it.
func homeless(s string) string {
	s = macHome.ReplaceAllString(s, "${1}~")
	s = windowsHome.ReplaceAllString(s, "~")
	if h := home.User(); len(h) > 1 {
		s = strings.ReplaceAll(s, h, "~")
	}
	return s
}
