// Package update finds new versions of the app and installs them. It's the only
// part of memrc that goes online.
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ErrUntrusted means a download isn't what was released.
var ErrUntrusted = errors.New("the download isn't signed by memrc, so it was thrown away")

// maxSize is far more than the app will ever be.
const maxSize = 200 << 20

// Source is where releases come from.
type Source struct {
	API string            // asked for the newest release
	Key ed25519.PublicKey // whoever can sign for this can release memrc
}

// Release is a version of the app.
type Release struct {
	Version string
	Notes   string
	pack    string
	sig     string
	Size    int64
}

// Latest asks for the newest release. One without a package for this computer
// doesn't count, and gives an empty Release.
func (s Source) Latest(ctx context.Context) (Release, error) {
	body, err := get(ctx, s.API, 1<<20)
	if err != nil {
		return Release{}, err
	}
	var r struct {
		Tag    string `json:"tag_name"`
		Body   string
		Assets []struct {
			Name string
			URL  string `json:"browser_download_url"`
			Size int64
		}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return Release{}, err
	}
	out := Release{Version: strings.TrimPrefix(r.Tag, "v"), Notes: r.Body}
	for _, a := range r.Assets {
		switch a.Name {
		case Package():
			out.pack, out.Size = a.URL, a.Size
		case Package() + ".sig":
			out.sig = a.URL
		}
	}
	if out.pack == "" || out.sig == "" {
		return Release{}, nil
	}
	return out, nil
}

// Package is the name of the installer for this kind of computer.
func Package() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	if runtime.GOOS == "windows" {
		return "memrc-windows-" + arch + "-setup.exe"
	}
	return "memrc-macos-" + arch + ".dmg"
}

// Newer says whether version a comes after b.
func Newer(a, b string) bool {
	x, y := numbers(a), numbers(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func numbers(version string) (out [3]int) {
	for i, part := range strings.SplitN(version, ".", 3) {
		out[i], _ = strconv.Atoi(part)
	}
	return out
}

// Signed is what gets signed. The version and the name are part of it, so an old
// package can't be passed off as a new one.
func Signed(version, name string, content []byte) []byte {
	sum := sha256.Sum256(content)
	return []byte("memrc " + version + " " + name + " " + hex.EncodeToString(sum[:]))
}

// Download fetches a release into dir and checks it. progress hears how far it
// is, in bytes.
func (s Source) Download(ctx context.Context, r Release, dir string, progress func(done, all int64)) (string, error) {
	sig, err := get(ctx, r.sig, 1<<10)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil {
		return "", ErrUntrusted
	}
	res, err := open(ctx, r.pack)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	content, err := io.ReadAll(&counter{r: io.LimitReader(res.Body, maxSize), all: r.Size, tell: progress})
	if err != nil {
		return "", err
	}
	name := Package()
	if !ed25519.Verify(s.Key, Signed(r.Version, name, content), raw) {
		return "", ErrUntrusted
	}
	path := filepath.Join(dir, name)
	return path, os.WriteFile(path, content, 0o600)
}

func get(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

func open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "memrc")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s said %s", req.URL.Host, res.Status)
	}
	return res, nil
}

// counter reports how much has been read.
type counter struct {
	r         io.Reader
	done, all int64
	tell      func(done, all int64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.done += int64(n)
	if c.tell != nil {
		c.tell(c.done, c.all)
	}
	return n, err
}
