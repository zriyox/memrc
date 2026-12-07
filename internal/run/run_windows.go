package run

import (
	"os/exec"
	"strings"
	"syscall"
)

// Hidden keeps a program from opening a window.
func Hidden(c *exec.Cmd) *exec.Cmd {
	const noWindow = 0x08000000
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	return c
}

// Plain is another way to write a path, without spaces if there is one. No two
// shells on Windows agree on quotes.
func Plain(path string) string {
	if !strings.ContainsAny(path, " &'()") {
		return path
	}
	long, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return path
	}
	buf := make([]uint16, 1024)
	n, err := syscall.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return path
	}
	return syscall.UTF16ToString(buf[:n])
}
