package claudefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zriyox/memrc/internal/confedit"
)

// Add puts one new memory into a Claude folder and returns its path. It's the
// only thing here that writes. Existing memories are never touched; the index
// gets one more line.
func Add(dir string, d Doc, title string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if d.Description == "" {
		d.Description = title
	}
	head := fmt.Sprintf("---\nname: %s\ndescription: %s\nmetadata:\n  type: %s\n", d.Name, strconv.Quote(d.Description), d.Kind)
	if d.Thread != "" {
		head += "  originSessionId: " + d.Thread + "\n"
	}
	path, err := create(dir, d.Name, head+"---\n\n"+d.Body+"\n")
	if err != nil {
		return "", err
	}
	// This would end the link early.
	title = strings.ReplaceAll(title, "](", "] (")
	if err := addToIndex(filepath.Join(dir, indexName), fmt.Sprintf("- [%s](%s)", title, filepath.Base(path))); err != nil {
		os.Remove(path) // or the next try would add it twice
		return "", err
	}
	return path, nil
}

// create writes a file under a name nobody uses yet.
func create(dir, name, body string) (string, error) {
	for i := 1; ; i++ {
		path := filepath.Join(dir, name+".md")
		if i > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s-%d.md", name, i))
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(body)
		if err := errors.Join(err, f.Close()); err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
}

// addToIndex puts a line above the others. Claude only reads the first part of
// a long index, so at the bottom it might never be seen.
func addToIndex(path, line string) error {
	old, print, err := confedit.Read(path)
	if err != nil {
		return err
	}
	lines := strings.SplitAfter(string(old), "\n")
	at := len(lines)
	for i, l := range lines {
		if indexLine.MatchString(l) {
			at = i
			break
		}
	}
	before := strings.Join(lines[:at], "")
	if before != "" && !strings.HasSuffix(before, "\n") {
		before += "\n"
	}
	return confedit.Write(path, []byte(before+line+"\n"+strings.Join(lines[at:], "")), print)
}
