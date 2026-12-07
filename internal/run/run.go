// Package run has what differs between systems when starting programs.
package run

import "runtime"

// Exe is what a program's file is called here.
func Exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
