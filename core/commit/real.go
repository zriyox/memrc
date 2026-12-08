package commit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/zriyox/memrc/internal/gitinfo"
)

var (
	// ErrNoFiles means a page about code doesn't say which.
	ErrNoFiles = errors.New("say which files it's about, with their paths")
	// ErrNotReal means a page is about code that isn't here.
	ErrNotReal = errors.New("not in the code here")

	quoted   = regexp.MustCompile("`([^`\n]+)`")
	whole    = regexp.MustCompile(`^` + mention.String() + `$`)
	lineNo   = regexp.MustCompile(`:\d+(-\d+)?$`)
	function = regexp.MustCompile(`^(?:[\p{L}\p{N}_$]+(?:\.|::|#|->))*([\p{L}_$][\p{L}\p{N}_$]*)\([^()]*\)$`)
)

// maxRead is the most of a file that's looked through for a function.
const maxRead = 2 << 20

// Real makes sure the files and functions a text mentions are in the code in dir:
// `src/login.ts` and `login()`.
func Real(ctx context.Context, dir, text string) error {
	tracked, err := gitinfo.Tracked(ctx, dir)
	if err != nil {
		return err
	}
	var files, calls, missing []string
	for _, w := range mention.FindAllString(text, -1) {
		if f := find(tracked, w); f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	for _, m := range quoted.FindAllStringSubmatch(text, -1) {
		w := lineNo.ReplaceAllString(m[1], "")
		if whole.MatchString(w) && strings.Contains(w, "/") && find(tracked, w) == "" {
			missing = append(missing, w)
		} else if function.MatchString(w) {
			calls = append(calls, w)
		}
	}
	if len(files) == 0 && len(missing) == 0 {
		return ErrNoFiles
	}
	if len(calls) > 0 {
		missing = append(missing, strangers(dir, files, calls)...)
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %s", ErrNotReal, strings.Join(missing, ", "))
	}
	return nil
}

// strangers are the functions that none of the files mention.
func strangers(dir string, files, calls []string) (out []string) {
	var code []string
	for _, f := range files {
		path := filepath.Join(dir, filepath.FromSlash(f))
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxRead {
			continue
		}
		if b, err := os.ReadFile(path); err == nil {
			code = append(code, string(b))
		}
	}
	for _, c := range calls {
		name := regexp.QuoteMeta(function.FindStringSubmatch(c)[1])
		is := regexp.MustCompile(`(^|[^\p{L}\p{N}_$])` + name + `($|[^\p{L}\p{N}_$])`)
		if !slices.ContainsFunc(code, is.MatchString) {
			out = append(out, c)
		}
	}
	return out
}
