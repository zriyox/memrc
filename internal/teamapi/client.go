package teamapi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxAnswer = 32 << 20
	// quietFor is how long a watched server may say nothing. It's supposed to
	// speak up every 25 seconds.
	quietFor = time.Minute
)

var (
	// ErrAddress means that isn't an address of a team's server.
	ErrAddress = errors.New("that isn't the address of a team")
	// ErrOffline means the server can't be reached.
	ErrOffline = errors.New("can't reach the team's server")
	// ErrCertificate means something else answered in the server's place.
	ErrCertificate = errors.New("this isn't the server you were told about")
)

// Error is the server saying no.
type Error struct {
	Status int
	Problem
}

func (e *Error) Error() string { return "the team's server said no: " + e.Code }

// Is reports whether err is the server saying no for this reason.
func Is(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// Address is where a team's server is. Cert and Password are only in the line
// that a public server prints.
type Address struct{ URL, Cert, Password string }

// ParseAddress understands what people paste: an address, with or without
// http:// and the port, or a public server's whole line.
func ParseAddress(line string) (Address, error) {
	line = strings.TrimSpace(line)
	if !strings.Contains(line, "://") {
		line = "http://" + line
	}
	u, err := url.Parse(line)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" || strings.ContainsAny(u.Hostname(), " \t") {
		return Address{}, ErrAddress
	}
	host := u.Host
	if u.Port() == "" {
		host += ":8787"
	}
	a := Address{URL: u.Scheme + "://" + host}
	if u.Scheme == "http" {
		return a, nil
	}
	cert, password, _ := strings.Cut(u.EscapedFragment(), ".")
	if sum, err := base64.RawURLEncoding.DecodeString(cert); err != nil || len(sum) != sha256.Size {
		return Address{}, ErrAddress // without it there's no telling who answers
	}
	if a.Password, err = url.QueryUnescape(password); err != nil {
		return Address{}, ErrAddress
	}
	a.Cert = cert
	return a, nil
}

// Client talks to one server.
type Client struct {
	url, token string
	http       *http.Client
}

// NewClient makes one. The token may be empty until we've joined.
func NewClient(address, cert, token string) *Client {
	t := &http.Transport{Proxy: nil, MaxIdleConns: 2, IdleConnTimeout: quietFor, TLSHandshakeTimeout: 10 * time.Second}
	// The certificate is the server's own, so there's nobody to vouch for it.
	// Being exactly the one we were told about is stricter than that.
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) == 0 {
			return ErrCertificate
		}
		sum := sha256.Sum256(s.PeerCertificates[0].Raw)
		if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(cert)) != 1 {
			return ErrCertificate
		}
		return nil
	}}
	return &Client{url: address, token: token, http: &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Close lets go of the connection.
func (c *Client) Close() { c.http.CloseIdleConnections() }

func (c *Client) send(ctx context.Context, method, path string, in any) (*http.Response, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	a, err := c.http.Do(r)
	if errors.Is(err, ErrCertificate) {
		return nil, ErrCertificate
	}
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrOffline, err)
	}
	if a.StatusCode == http.StatusOK {
		return a, nil
	}
	defer a.Body.Close()
	e := &Error{Status: a.StatusCode}
	if json.NewDecoder(io.LimitReader(a.Body, maxAnswer)).Decode(&e.Problem) != nil || e.Code == "" {
		return nil, fmt.Errorf("%w (it isn't one, or it's broken: %d)", ErrOffline, a.StatusCode)
	}
	if a.StatusCode >= http.StatusInternalServerError {
		return nil, fmt.Errorf("%w (%s)", ErrOffline, e.Code)
	}
	return nil, e
}

// Do asks for something and reads the answer into out.
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	a, err := c.send(ctx, method, path, in)
	if err != nil {
		return err
	}
	defer a.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(a.Body, maxAnswer)).Decode(out); err != nil {
		return fmt.Errorf("%w (%v)", ErrOffline, err)
	}
	return nil
}

// Watch calls fn whenever there's something to sync, until the line drops.
func (c *Client) Watch(ctx context.Context, in Sync, fn func()) error {
	ctx, hangUp := context.WithCancel(ctx)
	defer hangUp()
	a, err := c.send(ctx, http.MethodPost, "/v1/watch", in)
	if err != nil {
		return err
	}
	defer a.Body.Close()
	silence := time.AfterFunc(quietFor, hangUp)
	defer silence.Stop()
	for lines := bufio.NewScanner(a.Body); lines.Scan(); {
		silence.Reset(quietFor)
		if strings.HasPrefix(lines.Text(), "data:") {
			fn()
		}
	}
	return ErrOffline
}
