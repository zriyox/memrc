package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/teamapi"
	"github.com/zriyox/memrc/internal/text"
)

const (
	pageSize  = 500
	pageBytes = 8 << 20          // a quarter of what a client is willing to read
	pulse     = 25 * time.Second // keeps routers from closing a quiet connection
	maxScopes = 5000
	maxBox    = 256 << 10
)

// homePath is a path that only makes sense on someone's own computer.
var homePath = regexp.MustCompile(`/Users/[^/\s"']+/|[A-Za-z]:\\+Users\\`)

// put saves an item.
func (s *Server) put(r *http.Request, m member) (any, error) {
	var in teamapi.Put
	if err := read(r, &in); err != nil {
		return nil, err
	}
	ok, err := s.maySee(r.Context(), m, in.Item.Repo, in.Proof)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errNotFound
	}
	it, err := check(in.Item, m)
	if err != nil {
		return nil, err
	}
	it.Author = m.id
	if err := s.tx(r.Context(), func(tx *sql.Tx) error { it, err = save(r.Context(), tx, it); return err }); err != nil {
		return nil, err
	}
	s.hub.changed(it.Repo)
	return it, nil
}

// check refuses what doesn't belong on a team's server, whatever the client
// that sent it thinks.
func check(it teamapi.Item, m member) (teamapi.Item, error) {
	if _, err := uuid.Parse(it.ID); err != nil || it.Rev < 0 {
		return it, errBad
	}
	var into any
	switch it.Kind {
	case teamapi.KindMemory:
		into = &teamapi.Memory{}
	case teamapi.KindDoc, teamapi.KindMap:
		into = &teamapi.Doc{}
	case teamapi.KindPerson:
		into = &teamapi.Person{}
	case teamapi.KindKey:
		into = &teamapi.Key{}
	case teamapi.KindAsk:
		into = &teamapi.Ask{}
	case teamapi.KindGrant:
		into = &teamapi.Grant{}
	case teamapi.KindUse:
		into = &teamapi.Use{}
	default:
		return it, errBad
	}
	if !inPlace(it, m) {
		return it, errBad
	}
	if it.Gone {
		it.Data = json.RawMessage("{}")
		return it, nil
	}
	d := json.NewDecoder(bytes.NewReader(it.Data))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return it, errBad
	}
	if err := proper(into); err != nil {
		return it, err
	}
	// Written out again, so there's one way to spell it and nothing hides.
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(into); err != nil {
		return it, err
	}
	it.Data = bytes.TrimSpace(out.Bytes())
	return it, nil
}

// inPlace says whether someone may keep this kind of thing there. Members only
// speak for themselves, keys belong to a repository, and what's been written
// about one stays.
func inPlace(it teamapi.Item, m member) bool {
	switch it.Kind {
	case teamapi.KindPerson:
		return it.Repo == "" && it.ID == m.id && !it.Gone
	case teamapi.KindUse:
		return it.Repo != "" && it.Rev == 0 && !it.Gone
	case teamapi.KindKey, teamapi.KindAsk, teamapi.KindGrant:
		return it.Repo != ""
	}
	return true
}

// locked is true for what could be something locked. At least it isn't words.
func locked(box []byte) bool { return len(box) >= 29 && len(box) <= maxBox && !utf8.Valid(box) }

func proper(of any) error {
	var parts []string
	switch x := of.(type) {
	case *teamapi.Person:
		if len(x.Key) != 32 {
			return errBad
		}
		return nil
	case *teamapi.Ask:
		return nil
	case *teamapi.Grant:
		if !locked(x.Box) || x.Member == "" {
			return errBad
		}
		return nil
	case *teamapi.Key:
		if !locked(x.Box) {
			return errBad
		}
		parts = append([]string{x.Name, x.Group}, x.Envs...)
	case *teamapi.Use:
		parts = []string{x.Name, x.Key, x.Env, x.What, x.Agent, x.Note}
	case *teamapi.Memory:
		if x.Kind == "user" {
			return errPersonal // it's about a person, not the project
		}
		parts = []string{x.Title, x.Summary, x.Body, x.Quote, x.Agent}
	case *teamapi.Doc:
		parts = []string{x.Title, x.Folder, x.Body, x.Agent}
	}
	if strings.TrimSpace(parts[0]) == "" {
		return errBad
	}
	all := strings.Join(parts, "\n")
	switch {
	case text.HasKey(all):
		return errSecret
	case homePath.MatchString(all):
		return errPersonal
	}
	return nil
}

// allowed checks every repository someone asks about.
func (s *Server) allowed(r *http.Request, m member, in teamapi.Sync) (may, denied []string, err error) {
	if len(in.At) > maxScopes {
		return nil, nil, errBad
	}
	for repo := range in.At {
		ok, err := s.maySee(r.Context(), m, repo, in.Proofs[repo])
		if err != nil {
			return nil, nil, err
		}
		if ok {
			may = append(may, repo)
		} else {
			denied = append(denied, repo)
		}
	}
	return may, denied, nil
}

// sync hands over what changed.
func (s *Server) sync(r *http.Request, m member) (any, error) {
	var in teamapi.Sync
	if err := read(r, &in); err != nil {
		return nil, err
	}
	may, denied, err := s.allowed(r, m, in)
	if err != nil {
		return nil, err
	}
	out := teamapi.Changes{Items: []teamapi.Item{}, Denied: denied}
	size := 0
	for _, repo := range may {
		room := pageSize - len(out.Items)
		items, err := after(r.Context(), s.db.Read(), repo, in.At[repo], room+1)
		if err != nil {
			return nil, err
		}
		if len(items) > room {
			items, out.More = items[:room], true
		}
		// A page is also only so heavy: a client reads no more than it trusts,
		// and one it can't read it would ask for again, for ever.
		for _, it := range items {
			// As heavy as it is on the way out, where < and & grow sixfold.
			sent, err := json.Marshal(it)
			if err != nil {
				return nil, err
			}
			if size += len(sent); size > pageBytes && len(out.Items) > 0 {
				out.More = true
				return out, nil
			}
			out.Items = append(out.Items, it)
		}
	}
	return out, nil
}

// watch stays on the line and says when there's something to sync.
func (s *Server) watch(w http.ResponseWriter, r *http.Request) {
	m, err := s.who(r)
	var in teamapi.Sync
	if err == nil {
		err = read(r, &in)
	}
	var may []string
	if err == nil {
		may, _, err = s.allowed(r, m, in)
	}
	if err != nil {
		reply(w, nil, err)
		return
	}
	line := s.hub.join(m.id, may)
	defer s.hub.leave(line)
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	beat := time.NewTicker(pulse)
	defer beat.Stop()
	say := "data: ready\n\n"
	for {
		out.SetWriteDeadline(time.Now().Add(pulse)) // whoever stopped listening gets cut off
		if _, err := fmt.Fprint(w, say); err != nil || out.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case _, open := <-line.ring:
			if !open {
				return
			}
			say = "data: changed\n\n"
		case <-beat.C:
			say = ": still here\n\n"
		}
	}
}
