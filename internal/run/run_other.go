//go:build !windows

package run

import "os/exec"

// Hidden keeps a program from opening a window. Only Windows would.
func Hidden(c *exec.Cmd) *exec.Cmd { return c }

// Plain is another way to write a path, without spaces if there is one.
func Plain(path string) string { return path }
