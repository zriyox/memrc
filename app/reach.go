package main

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/zriyox/memrc/core"
	"github.com/zriyox/memrc/core/secret"
)

const reachWait = 5 * time.Second

// Reach finds out whether a server answers. It doesn't log on, so it can't lock
// anyone out. Behind a jump host, that's the one it asks.
func (a *API) Reach(projectID, id, env string) (string, error) {
	return with(a, func(ctx context.Context, app *core.App) (string, error) {
		params, err := plainParams(ctx, app, projectID, id, env)
		if err != nil {
			return "", err
		}
		host, port, jump := params["SSH_HOST"], params["SSH_PORT"], params["SSH_JUMP"]
		if jump != "" {
			host, port = jump, ""
			if _, h, ok := strings.Cut(host, "@"); ok {
				host = h
			}
			if h, p, err := net.SplitHostPort(host); err == nil {
				host, port = h, p
			}
		}
		if port == "" {
			port = "22"
		}
		switch {
		case !answers(ctx, net.JoinHostPort(host, port)):
			return "no", nil
		case jump != "":
			return "jump", nil
		}
		return "yes", nil
	})
}

// plainParams are the parts of a key that aren't secret: one of a project's, or
// the user's own.
func plainParams(ctx context.Context, app *core.App, projectID, id, env string) (map[string]string, error) {
	out := map[string]string{}
	add := func(all []secret.Param) {
		for _, p := range all {
			out[p.Name] = p.Plain
		}
	}
	if projectID == "" {
		x, err := app.Secrets.Get(ctx, id)
		add(x.Params)
		return out, err
	}
	x, _, err := app.TeamKeys.Find(ctx, projectID, id)
	for _, e := range x.Envs {
		if e.Name == env {
			add(e.Params)
		}
	}
	return out, err
}

// answers is true if there's an ssh server at an address.
func answers(ctx context.Context, address string) bool {
	d := net.Dialer{Timeout: reachWait}
	c, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(reachWait))
	hello := make([]byte, 4)
	n, _ := c.Read(hello)
	return string(hello[:n]) == "SSH-"
}
