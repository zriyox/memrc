//go:build unix

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestRunStopsOnCtrlC(t *testing.T) {
	b := newBox(t)
	b.saveKey("x", "K_KEY", fakeKey(1))
	// Ctrl-C goes to the whole group, as it does in a terminal.
	mark := fmt.Sprintf("300.%d", os.Getpid())
	c := b.cmd("secret", "run", "x", "--note", "n", "--", "sleep", mark)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Start()
	time.Sleep(400 * time.Millisecond)
	syscall.Kill(-c.Process.Pid, syscall.SIGINT)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		t.Fatal("Ctrl-C didn't stop it")
	}
	if code := c.ProcessState.ExitCode(); code != 130 {
		t.Errorf("after Ctrl-C: exit %d", code)
	}
	if ps, _ := exec.Command("ps", "-axww", "-o", "args=").Output(); bytes.Contains(ps, []byte("sleep "+mark)) {
		t.Error("it left something running")
	}
}
