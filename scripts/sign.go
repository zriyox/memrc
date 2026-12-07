//go:build ignore

// Signs a package for release, so the app will install it.
//
//	go run scripts/sign.go keygen > private.key      prints the public half
//	go run scripts/sign.go 0.1.0 memrc-macos-arm64.zip < private.key
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/zriyox/memrc/internal/update"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "keygen" {
		public, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString(private.Seed()))
		fmt.Fprintln(os.Stderr, base64.StdEncoding.EncodeToString(public))
		return
	}
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(in)))
	if err != nil || len(seed) != ed25519.SeedSize {
		log.Fatal("that isn't a signing key")
	}
	content, err := os.ReadFile(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), update.Signed(os.Args[1], filepath.Base(os.Args[2]), content))
	if err := os.WriteFile(os.Args[2]+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}
}
