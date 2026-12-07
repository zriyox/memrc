//go:build unix

package vault

import "os"

func loose(info os.FileInfo) bool { return info.Mode().Perm()&0o077 != 0 }
