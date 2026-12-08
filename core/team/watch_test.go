package team

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWatchingIsFast(t *testing.T) {
	_, _, ann, bob, a, _ := pair(t)
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	told := make(chan struct{}, 100)
	go bob.Watch(c, func() { told <- struct{}{} })
	time.Sleep(300 * time.Millisecond)
	for i := range 20 {
		m := ann.adds(ann.in(a), fmt.Sprint("n", i), "")
		ann.Share(ctx, m.ID, ann.in(a).ID, a, false)
		ann.syncs()
		for late := time.After(time.Second); len(strings.Split(bob.titles(), ", ")) <= i || bob.titles() == ""; {
			select {
			case <-told:
			case <-late:
				t.Fatalf("%d took over a second", i)
			}
		}
	}
	if got := strings.Split(bob.titles(), ", "); len(got) != 20 {
		t.Errorf("bob has %d", len(got))
	}
}

func TestHearingOfNewNamesAndWhoIsOnline(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	m := ann.shares(ann.in(a), "shared")
	ann.syncs()
	bob.syncs()
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	told := make(chan struct{}, 100)
	go bob.Watch(c, func() { told <- struct{}{} })
	time.Sleep(300 * time.Millisecond)
	quiet := func() {
		for time.Sleep(200 * time.Millisecond); len(told) > 0; {
			<-told
		}
	}
	heard := func(what string) {
		t.Helper()
		select {
		case <-told:
		case <-time.After(2 * time.Second):
			t.Errorf("bob never heard that ann is %s", what)
		}
		quiet()
	}
	quiet()
	ra, _ := ann.Of(ctx, ann.in(a).ID)
	rb, _ := bob.Of(ctx, bob.in(b).ID)
	me, _ := ann.Me(ctx, ra.TeamID)
	if err := bob.Ask(ctx, rb.TeamID, "PUT", "/v1/members/"+me, map[string]string{"note": "Annie"}, nil); err != nil {
		t.Fatal(err)
	}
	heard("called Annie")
	if all, _ := bob.All(ctx); all[m.ID].Who != "Annie" {
		t.Errorf("%+v", all[m.ID])
	}
	here, leave := context.WithCancel(ctx)
	go ann.Watch(here, func() {})
	heard("online")
	leave()
	heard("offline")
}
