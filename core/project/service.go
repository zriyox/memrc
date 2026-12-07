// Package project works out which project a folder belongs to.
package project

import (
	"context"
	"database/sql"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/zriyox/memrc/internal/db"
)

// Project is a repository or folder that memories belong to. Root is empty when
// we only know it from an old Claude folder.
type Project struct {
	ID, Name, Root string
}

// Service looks projects up and remembers new ones.
type Service struct{ db *db.DB }

// New makes a Service.
func New(d *db.DB) *Service { return &Service{db: d} }

// Resolve says which project dir belongs to, registering it the first time. It
// returns nil for a folder that can't be a project. When the database is
// read-only an unknown project comes back without an ID.
func (s *Service) Resolve(ctx context.Context, dir string) (*Project, error) {
	place, err := Locate(dir)
	if err != nil || place.Root == "" {
		return nil, err
	}
	aliases := aliasesOf(place)
	known, err := lookup(ctx, s.db.Read(), aliases)
	if err != nil {
		return nil, err
	}
	if known.complete(len(aliases)) {
		return &known.project, nil
	}
	if s.db.ReadOnly() {
		if known.project.ID == "" {
			return &Project{Name: filepath.Base(place.Root), Root: place.Root}, nil
		}
		return &known.project, nil
	}
	var p Project
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		p, err = register(ctx, tx, place)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ForClaude says which project a Claude memory folder belongs to. roots are the
// places it might have been made for. It runs inside the caller's transaction.
func ForClaude(ctx context.Context, tx *sql.Tx, folder string, roots []string) (Project, error) {
	alias := "claude:" + folder
	for _, root := range roots {
		if place, ok := matches(folder, root); ok {
			return register(ctx, tx, place, alias)
		}
	}
	known, err := lookup(ctx, tx, []string{alias})
	if err != nil {
		return Project{}, err
	}
	if owner, ok := known.owners[alias]; ok {
		return owner, nil
	}
	return create(ctx, tx, Project{Name: shortName(folder)}, []string{alias})
}

// matches checks that a Claude folder really was made for root. Older versions
// of Claude gave worktrees a folder of their own.
func matches(folder, root string) (Place, bool) {
	place, err := Locate(root)
	if err != nil || place.Root == "" {
		return Place{}, false
	}
	return place, ClaudeFolder(root) == folder || ClaudeFolder(place.Root) == folder
}

// shortName makes something readable out of a Claude folder name, which is a
// whole path with everything but letters and digits replaced by dashes.
func shortName(folder string) string {
	name := strings.Trim(folder, "-")
	if i := strings.LastIndex(name, "--"); i >= 0 {
		name = name[i+2:]
	}
	for len(name) > 32 && strings.Contains(name[len(name)-32:], "-") {
		_, name, _ = strings.Cut(name, "-")
	}
	if name == "" {
		return folder
	}
	return name
}

// register finds or creates the project for a place and notes every name it
// goes by, so it's still found after the folder moves or the remote changes.
func register(ctx context.Context, tx *sql.Tx, place Place, more ...string) (Project, error) {
	aliases := aliasesOf(place)
	for _, alias := range more {
		if !slices.Contains(aliases, alias) {
			aliases = append(aliases, alias)
		}
	}
	known, err := lookup(ctx, tx, aliases)
	if err != nil {
		return Project{}, err
	}
	p := known.project
	if p.ID == "" {
		aliases = slices.DeleteFunc(aliases, func(a string) bool { _, taken := known.owners[a]; return taken })
		return create(ctx, tx, Project{Name: filepath.Base(place.Root), Root: place.Root}, aliases)
	}
	if p.Root == "" {
		p.Name, p.Root = filepath.Base(place.Root), place.Root
		if err := setRoot(ctx, tx, p); err != nil {
			return Project{}, err
		}
	}
	for _, alias := range aliases {
		owner, taken := known.owners[alias]
		switch {
		case !taken:
			err = addAlias(ctx, tx, alias, p.ID)
		case owner.ID != p.ID && owner.Root == "":
			// The placeholder made for an old Claude folder is this project.
			err = merge(ctx, tx, owner.ID, p.ID)
		}
		if err != nil {
			return Project{}, err
		}
	}
	return p, nil
}

func create(ctx context.Context, tx *sql.Tx, p Project, aliases []string) (Project, error) {
	p.ID = uuid.Must(uuid.NewV7()).String()
	if err := insert(ctx, tx, p); err != nil {
		return Project{}, err
	}
	for _, alias := range aliases {
		if err := addAlias(ctx, tx, alias, p.ID); err != nil {
			return Project{}, err
		}
	}
	return p, nil
}

// aliasesOf lists the names a place goes by, strongest first.
func aliasesOf(place Place) []string {
	aliases := []string{"path:" + place.Root}
	if r := place.mainRemote(); r != "" {
		aliases = append(aliases, "remote:"+r)
	}
	return append(aliases, "claude:"+ClaudeFolder(place.Root))
}

var notAlphanumeric = regexp.MustCompile(`[^A-Za-z0-9]`)

// ClaudeFolder is the name Claude gives the folder for a project path. Claude
// counts UTF-16 units, so a character outside the basic plane becomes two
// dashes.
func ClaudeFolder(root string) string {
	var out []byte
	for _, r := range root {
		switch {
		case r < 128 && !notAlphanumeric.MatchString(string(r)):
			out = append(out, byte(r))
		case r > 0xFFFF:
			out = append(out, '-', '-')
		default:
			out = append(out, '-')
		}
	}
	return string(out)
}

// NameOf says which project a folder belongs to, empty if it's in none. Unlike
// Resolve, it doesn't write anything down.
func (s *Service) NameOf(ctx context.Context, dir string) string {
	if dir == "" {
		return ""
	}
	place, err := Locate(dir)
	if err != nil || place.Root == "" {
		return ""
	}
	if known, err := lookup(ctx, s.db.Read(), aliasesOf(place)); err == nil && known.project.ID != "" {
		return known.project.Name
	}
	return filepath.Base(place.Root)
}
