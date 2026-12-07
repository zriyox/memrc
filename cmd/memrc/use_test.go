package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadingSaysWhoAndWhere(t *testing.T) {
	b := newBox(t)
	b.ok("add", "--title", "use pnpm", "--body", "the details")
	for range 2 {
		c := b.cmd("show", "m1")
		c.Env = append(c.Env, "MEMRC_AGENT=codex")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	b.ok("recall", "pnpm") // only titles, so that isn't reading
	d, err := sql.Open("sqlite", filepath.Join(b.home, ".memrc/memrc.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var agent, project string
	var lines, times int
	if err := d.QueryRow(`SELECT count(*), max(agent), max(project), max(times) FROM memory_use`).Scan(&lines, &agent, &project, &times); err != nil {
		t.Fatal(err)
	}
	if lines != 1 || agent != "codex" || !strings.HasPrefix(project, "app") || times != 2 {
		t.Errorf("%d lines: %s in %s, %d times", lines, agent, project, times)
	}
}
