// Command memrc-server is what a team's memrcs meet at.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/zriyox/memrc/server"
)

var version = "0.1.0-dev"

// memoryGoal is how much memory Go tries to make do with.
const memoryGoal = 64 << 20

type settings struct {
	data, public, password, moved string
	port                          int
}

func main() {
	var o settings
	flag.StringVar(&o.data, "data", "memrc-team", "the folder to keep everything in")
	flag.IntVar(&o.port, "port", 8787, "the port to listen on")
	flag.StringVar(&o.password, "password", os.Getenv("MEMRC_PASSWORD"), "what people need to join; or set MEMRC_PASSWORD")
	flag.StringVar(&o.public, "public", "", "be reachable from the internet, at this `address`")
	flag.StringVar(&o.moved, "moved", "", "send everyone to this new `address`")
	show := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *show {
		fmt.Println(version)
		return
	}
	debug.SetMemoryLimit(memoryGoal)
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "memrc-server:", err)
		os.Exit(1)
	}
}

func run(o settings) error {
	s, err := server.Open(o.data, server.Options{Public: o.public != "", Password: o.password, Moved: o.moved})
	if err != nil {
		return err
	}
	defer s.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	open, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	h := &http.Server{
		Addr: fmt.Sprintf(":%d", o.port), Handler: s.Handler(), BaseContext: func(net.Listener) context.Context { return open },
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
		ErrorLog: log.New(quiet{}, "", 0),
	}
	line, err := net.Listen("tcp", h.Addr)
	if err != nil {
		return err
	}
	if o.public != "" {
		cert, print, err := s.Certificate()
		if err != nil {
			return err
		}
		line = tls.NewListener(line, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}})
		fmt.Println("Send this line to your team. It has the password in it, so keep it among you:")
		fmt.Println("  " + publicLine(o, print))
	} else {
		fmt.Println("Your team can connect to:")
		for _, a := range addresses() {
			fmt.Printf("  http://%s:%d\n", a, o.port)
		}
	}
	var rest sync.WaitGroup
	rest.Go(func() { backUp(ctx, s) })
	rest.Go(func() {
		<-ctx.Done()
		time.AfterFunc(time.Second, hangUp) // those who only listen; what's being saved is done by then
		late, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		h.Shutdown(late)
	})
	err = h.Serve(line)
	stop()
	rest.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func publicLine(o settings, print string) string {
	password := o.password
	if password == "" {
		password = "YOUR-PASSWORD"
	}
	return fmt.Sprintf("https://%s#%s.%s", net.JoinHostPort(o.public, fmt.Sprint(o.port)), print, url.QueryEscape(password))
}

func backUp(ctx context.Context, s *server.Server) {
	for {
		if err := s.Backup(ctx); err != nil && ctx.Err() == nil {
			log.Print("backup: ", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

// addresses are where this computer can be reached on its own network.
func addresses() []string {
	all, _ := net.InterfaceAddrs()
	var out []string
	for _, a := range all {
		p, err := netip.ParsePrefix(a.String())
		if err == nil && p.Addr().Is4() && p.Addr().IsPrivate() && !slices.Contains(out, p.Addr().String()) {
			out = append(out, p.Addr().String())
		}
	}
	if len(out) == 0 {
		return []string{"127.0.0.1"}
	}
	return out
}

// quiet swallows what browsers and scanners cause.
type quiet struct{}

func (quiet) Write(b []byte) (int, error) { return len(b), nil }
