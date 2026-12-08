package server

import (
	"context"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"maps"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/zriyox/memrc/internal/teamapi"
)

const (
	passwordRounds = 200_000
	saltSize       = 16
	triesAllowed   = 5
	triesWindow    = time.Minute
	triesKept      = 10_000 // addresses
	seenEvery      = int64(time.Minute / time.Millisecond)
	hereFor        = int64(5 * time.Minute / time.Millisecond) // how long after their last word someone counts as here
)

// carrierRange is for networks behind a provider's own router. VPNs use it, too.
var carrierRange = netip.MustParsePrefix("100.64.0.0/10")

// guard turns away strangers, and everyone if the server has moved.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.opts.Public && !nearby(r.RemoteAddr) {
			reply(w, nil, errOutside)
			return
		}
		if s.opts.Moved != "" && r.URL.Path != "/v1/hello" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusGone)
			w.Write(movedBody(s.opts.Moved))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// nearby is true for addresses on this computer or this network.
func nearby(remote string) bool {
	at, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	ip := at.Addr().Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || carrierRange.Contains(ip)
}

// member is who's asking.
type member struct {
	id     string
	admin  bool
	locked bool
}

// who is asking. Those who don't know the new password yet don't get in.
func (s *Server) who(r *http.Request) (member, error) {
	m, err := s.holder(r)
	if err == nil && m.locked {
		err = errPassword
	}
	return m, err
}

func (s *Server) holder(r *http.Request) (member, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return member{}, errToken
	}
	return s.memberByToken(r.Context(), tokenHash(token))
}

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// maySee reports whether someone may see a repository: the admin, or whoever
// can show they have the code.
func (s *Server) maySee(ctx context.Context, m member, repo, proof string) (bool, error) {
	if repo == "" {
		return true, nil
	}
	want, err := s.repoProof(ctx, repo)
	if err != nil || want == nil {
		return false, err
	}
	return m.admin || subtle.ConstantTimeCompare(want, tokenHash(proof)) == 1, nil
}

// hello says who the server is. A client that followed it to a new address can
// tell whether it's still the same one.
func (s *Server) hello(r *http.Request, _ member) (any, error) {
	has, err := s.hasPassword(r.Context())
	if err != nil {
		return nil, err
	}
	nonce := r.URL.Query().Get("nonce")
	if len(nonce) > 100 {
		return nil, errBad
	}
	return teamapi.Hello{
		Key: s.key.Public().(ed25519.PublicKey), Sig: ed25519.Sign(s.key, teamapi.HelloText(nonce, s.opts.Moved)),
		Password: has, Moved: s.opts.Moved,
	}, nil
}

func (s *Server) signingKey(ctx context.Context) (ed25519.PrivateKey, error) {
	var seed []byte
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var err error
		if seed, err = meta(ctx, tx, "key"); err != nil || seed != nil {
			return err
		}
		seed = make([]byte, ed25519.SeedSize)
		rand.Read(seed)
		return setMeta(ctx, tx, "key", seed)
	})
	if err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func (s *Server) hasPassword(ctx context.Context) (bool, error) {
	v, err := meta(ctx, s.db.Read(), "password")
	return v != nil, err
}

// setPassword changes the password. Everyone has to know the new one.
func (s *Server) setPassword(ctx context.Context, password string) error {
	kept, err := meta(ctx, s.db.Read(), "password")
	if err != nil {
		return err
	}
	if kept != nil {
		if same, err := matches(password, kept); err != nil || same {
			return err
		}
	}
	salt := make([]byte, saltSize)
	rand.Read(salt)
	sum, err := stretch(password, salt)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := setMeta(ctx, tx, "password", append(salt, sum...)); err != nil {
			return err
		}
		return lockAll(ctx, tx)
	})
}

func matches(password string, kept []byte) (bool, error) {
	sum, err := stretch(password, kept[:saltSize])
	return err == nil && subtle.ConstantTimeCompare(sum, kept[saltSize:]) == 1, err
}

// unlock lets someone back in who knows the new password.
func (s *Server) unlock(r *http.Request, _ member) (any, error) {
	var in teamapi.Known
	if err := read(r, &in); err != nil {
		return nil, err
	}
	m, err := s.holder(r)
	if err != nil {
		return nil, err
	}
	if err := s.checkPassword(r, in.Password); err != nil {
		return nil, err
	}
	return nil, s.tx(r.Context(), func(tx *sql.Tx) error { return unlockOne(r.Context(), tx, m.id) })
}

func stretch(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, passwordRounds, sha256.Size)
}

// checkPassword lets someone in who knows it, or anyone if there is none.
func (s *Server) checkPassword(r *http.Request, password string) error {
	kept, err := meta(r.Context(), s.db.Read(), "password")
	if err != nil || kept == nil {
		return err
	}
	from := host(r.RemoteAddr)
	if !s.tries.allow(from) {
		return errTooMany
	}
	if ok, err := matches(password, kept); err != nil {
		return err
	} else if !ok {
		return errPassword
	}
	s.tries.forget(from)
	return nil
}

func host(remote string) string {
	at, err := netip.ParseAddrPort(remote)
	if err != nil {
		return remote
	}
	return at.Addr().Unmap().String()
}

// tries keeps people from guessing passwords.
type tries struct {
	mu   sync.Mutex
	from map[string][]time.Time
}

// allow counts a try and says whether it's still within reason. It counts
// before anyone looks at the password, so trying many at once doesn't help.
func (t *tries) allow(from string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.from == nil {
		t.from = map[string][]time.Time{}
	}
	if len(t.from) > triesKept {
		maps.DeleteFunc(t.from, func(_ string, at []time.Time) bool { return time.Since(at[len(at)-1]) > triesWindow })
	}
	if len(t.from) > triesKept && t.from[from] == nil {
		return false // someone is trying from everywhere at once
	}
	var recent []time.Time
	for _, at := range t.from[from] {
		if time.Since(at) < triesWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) >= triesAllowed {
		t.from[from] = recent
		return false
	}
	t.from[from] = append(recent, time.Now())
	return true
}

func (t *tries) forget(from string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.from, from)
}
