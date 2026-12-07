//go:build e2e

package main

import (
	"os"

	"github.com/zriyox/memrc/internal/update"
)

// Tests release their own versions.
func init() {
	api := os.Getenv("MEMRC_E2E_API")
	if api == "" {
		return
	}
	releases = update.Source{API: api, Key: decode(os.Getenv("MEMRC_E2E_KEY"))}
	for _, name := range []string{"HOME", "MEMRC_INBOX", "MEMRC_E2E", "MEMRC_E2E_API", "MEMRC_E2E_KEY"} {
		reopenWith = append(reopenWith, "--env", name+"="+os.Getenv(name))
	}
}
