package main

import (
	"strings"
	"testing"
)

// A colleague with a fresh memrc joins without picking anything: memrc has
// never seen any of their folders. The first session in a repository the team
// shares has to bring it in by itself.
func TestANewcomerPicksNothingAndStillGetsTheTeamsRepositories(t *testing.T) {
	o := newOffice(t)
	o.ann.ok("team", "join", o.url, "--name", "Ann")
	o.ann.ok("team", "add")
	o.ann.ok("add", "--new", "--team", "--title", "prices are in cents")
	o.ann.ok("team")

	// He joins from somewhere else, as the app does: not from inside the repository.
	c := o.bob.cmd("team", "join", o.url, "--name", "Bob")
	c.Dir = o.bob.home
	raw, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	t.Logf("joining said: %s", strings.TrimSpace(string(raw)))
	c = o.bob.cmd("team")
	c.Dir = o.bob.home
	raw, _ = c.CombinedOutput()
	if strings.Contains(string(raw), "acme/app") {
		t.Fatalf("the test is wrong: it's shared before any session: %s", raw)
	}
	first := o.bob.begins("s1")
	status := o.bob.ok("team")
	t.Logf("after the first session, team says: %s", strings.TrimSpace(status))
	if !strings.Contains(status, "acme/app") {
		t.Fatalf("the repository didn't come in by itself")
	}
	second := o.bob.begins("s2")
	if !strings.Contains(first+second, "prices are in cents") {
		t.Fatalf("and the team's memory isn't there:\n%s\n---\n%s", first, second)
	}
	if strings.Contains(first, "prices are in cents") {
		t.Log("the memory was there in the very first session")
	} else {
		t.Log("the memory only showed up in the second session")
	}
}
