//go:build !unix

package vault

import "os"

func loose(os.FileInfo) bool { return false }
