//go:build e2e

package main

import "os"

// Lets scripts/try-window.mjs look inside the window.
func init() {
	if port := os.Getenv("MEMRC_E2E"); port != "" {
		browser = []string{"--remote-debugging-port=" + port}
	}
}
