package team

import (
	"testing"

	"github.com/zriyox/memrc/core/memory"
)

// The memories page has what's the user's alone. What a team shares, theirs or
// a colleague's, is on the team's page, and tells who wrote it and whether the
// server has it yet.
func TestWhatsPersonalAndWhatsTheTeams(t *testing.T) {
	_, _, ann, bob, a, b := pair(t)
	pr := ann.in(a)
	ann.adds(pr, "only ann's", "")
	ann.shares(pr, "ann shares this")
	bob.shares(bob.in(b), "bob shares this")
	ann.syncs()

	mine, err := ann.mem.List(ctx, memory.Filter{ProjectID: pr.ID, Only: true, Personal: true})
	if err != nil || len(mine) != 1 || mine[0].Title != "only ann's" {
		t.Fatalf("personal: %+v %v", mine, err)
	}
	if all, _ := ann.mem.List(ctx, memory.Filter{ProjectID: pr.ID, Only: true}); len(all) != 3 {
		t.Errorf("all: %d", len(all))
	}
	if n, _ := ann.mem.CountByProject(ctx, true); n[pr.ID] != 1 {
		t.Errorf("personal count %v", n)
	}
	if n, _ := ann.mem.CountByProject(ctx, false); n[pr.ID] != 3 {
		t.Errorf("count %v", n)
	}

	waiting := ann.adds(pr, "not sent yet", "")
	if _, err := ann.Share(ctx, waiting.ID, pr.ID, pr.Root, false); err != nil {
		t.Fatal(err)
	}
	all, err := ann.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	me, _ := ann.Me(ctx, all[waiting.ID].TeamID)
	him, _ := bob.Me(ctx, all[waiting.ID].TeamID)
	byTitle := map[string]Shared{}
	for id, x := range all {
		byTitle[ann.get(id).Title] = x
	}
	for title, want := range map[string]Shared{
		"ann shares this": {Author: me, Mine: true, Sent: true},
		"bob shares this": {Author: him, Sent: true},
		"not sent yet":    {Author: me, Mine: true},
	} {
		got := byTitle[title]
		if got.Author != want.Author || got.Mine != want.Mine || got.Sent != want.Sent {
			t.Errorf("%s: %+v", title, got)
		}
	}
	ann.syncs()
	if all, _ := ann.All(ctx); !all[waiting.ID].Sent {
		t.Error("still not sent after syncing")
	}
}
