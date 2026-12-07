// Package skills holds what memrc teaches agents.
package skills

import _ "embed"

// Memrc is the skill that tells an agent how to use memrc.
//
//go:embed memrc/SKILL.md
var Memrc string

// Note is the short version, for the file with the user's own instructions.
//
//go:embed note.md
var Note string
