// Package teamapi is what memrc and a team's server say to each other.
package teamapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Kinds of items.
const (
	KindMemory = "memory"
	KindDoc    = "doc"
	KindMap    = "map"    // a page about one part of the code
	KindPerson = "person" // how to lock something for a member; its ID is theirs
	KindKey    = "key"    // locked
	KindAsk    = "ask"    // someone would like to use a repository's keys
	KindGrant  = "grant"  // and now they can
	KindUse    = "use"    // what a key was used for; nobody can change one
)

// Item is one thing a team shares. To change one, send the Rev you last saw.
type Item struct {
	ID     string          `json:"id"`
	Repo   string          `json:"repo,omitempty"` // empty means every project
	Kind   string          `json:"kind"`
	Rev    int64           `json:"rev"`
	Seq    int64           `json:"seq,omitempty"` // counts the changes in its repository
	Author string          `json:"author,omitempty"`
	At     int64           `json:"at,omitempty"`
	Gone   bool            `json:"gone,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

// Memory is what's in an item that is a memory.
type Memory struct {
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	Body    string `json:"body,omitempty"`
	Quote   string `json:"quote,omitempty"`
	Kind    string `json:"kind"`
	Agent   string `json:"agent,omitempty"`
	Mark    *Mark  `json:"mark,omitempty"`
}

// Mark says which code something is about: a commit, and what the files were
// like then.
type Mark struct {
	Commit string            `json:"commit,omitempty"`
	Files  map[string]string `json:"files,omitempty"` // path to a hash
}

// Doc is what's in an item that is a document or a page of the code map.
type Doc struct {
	Title  string `json:"title"`
	Folder string `json:"folder,omitempty"`
	Body   string `json:"body"`
	Agent  string `json:"agent,omitempty"`
	Mark   *Mark  `json:"mark,omitempty"`
}

// Person is how to lock something for a member.
type Person struct {
	Key []byte `json:"key"`
}

// Key is one that a repository's colleagues share. What it says is in Box, which
// only they can open.
type Key struct {
	Name  string   `json:"name"`
	Group string   `json:"group,omitempty"` // api, ssh or db
	Envs  []string `json:"envs"`
	Epoch int64    `json:"epoch"` // which ring it's locked with
	Box   []byte   `json:"box"`
}

// Ask is empty: who and where is all there is to it.
type Ask struct{}

// Grant is a repository's ring, locked for one member.
type Grant struct {
	Member string `json:"member"`
	Epoch  int64  `json:"epoch"`
	Box    []byte `json:"box"`
}

// Use is a line in what became of a key.
type Use struct {
	Key   string `json:"key"` // its ID
	Name  string `json:"name"`
	Env   string `json:"env,omitempty"`
	What  string `json:"what"` // used, seen, replaced or shared
	Agent string `json:"agent,omitempty"`
	Note  string `json:"note,omitempty"`
	At    int64  `json:"at"` // when it happened, which may be before anyone could tell
}

// Put saves an item. Proof shows we have its repository.
type Put struct {
	Item  Item   `json:"item"`
	Proof string `json:"proof,omitempty"`
}

// Sync asks for everything that changed. At says how far we got in each
// repository, "" being every project. Proofs show we have them.
type Sync struct {
	At     map[string]int64  `json:"at"`
	Proofs map[string]string `json:"proofs,omitempty"`
}

// Changes is the answer to Sync. Ask again if there's More.
type Changes struct {
	Items  []Item   `json:"items"`
	More   bool     `json:"more,omitempty"`
	Denied []string `json:"denied,omitempty"` // repositories we may not see
}

// Join is how a computer becomes part of a team.
type Join struct {
	Name     string `json:"name"`
	Note     string `json:"note,omitempty"`
	Password string `json:"password,omitempty"`
}

// Joined is the answer. The token is told only once.
type Joined struct {
	Token  string `json:"token"`
	Member Member `json:"member"`
}

// Member is one person's computer.
type Member struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Note   string `json:"note,omitempty"`
	Admin  bool   `json:"admin,omitempty"`
	Online bool   `json:"online,omitempty"`
	Seen   int64  `json:"seen,omitempty"`
}

// Repo is a repository the team shares.
type Repo struct {
	ID    string `json:"id"`
	Proof string `json:"proof,omitempty"`
	Name  string `json:"name"`
}

// Known asks which of these repositories the team already shares.
type Known struct {
	IDs      []string `json:"ids"`
	Password string   `json:"password,omitempty"`
}

// KnownRepos is the answer. Orgs are hashes, see OrgHash.
type KnownRepos struct {
	IDs  []string `json:"ids"`
	Orgs []string `json:"orgs"`
}

// Hello is who the server says it is. Sig proves it.
type Hello struct {
	Key      []byte `json:"key"`
	Sig      []byte `json:"sig"`
	Password bool   `json:"password,omitempty"` // it takes one to join
	Moved    string `json:"moved,omitempty"`
}

// HelloText is what the server signs.
func HelloText(nonce, moved string) []byte {
	return []byte("memrc hello\n" + nonce + "\n" + moved)
}

// Problem is what an error says.
type Problem struct {
	Code  string `json:"code"`
	Moved string `json:"moved,omitempty"`
	Item  *Item  `json:"item,omitempty"` // what's there instead, if it changed
}

// RepoOf turns the first commit of a repository into what the server knows it
// by. Without the code there's no way to tell either.
func RepoOf(firstCommit, name string) Repo {
	first := strings.ToLower(strings.TrimSpace(firstCommit))
	return Repo{ID: hash("memrc repo\n" + first)[:32], Proof: hash("memrc proof\n" + first), Name: name}
}

// OrgHash lets someone recognize a name they know without being told others.
func OrgHash(name string) string {
	return hash("memrc org\n" + strings.ToLower(strings.TrimSpace(name)))
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
