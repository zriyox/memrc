package main

import (
	"context"
	"net"
	"testing"
)

func TestWhetherAServerAnswers(t *testing.T) {
	serve := func(says string) string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				c.Write([]byte(says))
				c.Close()
			}
		}()
		return l.Addr().String()
	}
	ctx := context.Background()
	if !answers(ctx, serve("SSH-2.0-OpenSSH_9.9\r\n")) {
		t.Error("that's one")
	}
	if answers(ctx, serve("HTTP/1.1 400\r\n")) || answers(ctx, "127.0.0.1:1") {
		t.Error("that isn't one")
	}
}
