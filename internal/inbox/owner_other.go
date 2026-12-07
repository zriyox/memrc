//go:build !unix

package inbox

import "os"

func ours(os.FileInfo) bool { return true }
