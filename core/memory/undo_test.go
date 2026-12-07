package memory

import (
	"errors"
	"testing"
)

func get(t *testing.T, s *Service, ref string) Memory {
	t.Helper()
	m, err := s.Get(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// edits makes three different changes to m1 and returns their event numbers.
func edits(t *testing.T, s *Service) (ids []int64) {
	t.Helper()
	ids = append(ids, add(t, s, Draft{Title: "second", Body: "new body", Kind: "feedback"}, AddMode{Update: "m1"}).EventID)
	for _, fn := range []func() (int64, error){
		func() (int64, error) { return s.SetScope(ctx, "m1", "", "you") },
		func() (int64, error) { return s.Pin(ctx, "m1", true, "you") },
	} {
		id, err := fn()
		if err != nil || id == 0 {
			t.Fatal(id, err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestUndoingThreeEditsBackwards(t *testing.T) {
	s := setup(t)
	first := add(t, s, Draft{Title: "first", Summary: "sum", Body: "body", Quote: "words"}, AddMode{})
	want := get(t, s, "m1").snapshot()
	ids := edits(t, s)
	for i := len(ids) - 1; i >= 0; i-- {
		if _, err := s.Undo(ctx, ids[i], "you"); err != nil {
			t.Fatalf("undo %d: %v", i, err)
		}
	}
	if got := get(t, s, "m1").snapshot(); got != want {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if _, err := s.Undo(ctx, first.EventID, "you"); err != nil {
		t.Fatal(err)
	}
	if got := get(t, s, "m1"); got.State != Archived {
		t.Fatalf("undoing the first save left it %s", got.State)
	}
}

func TestUndoAndRedoManyTimes(t *testing.T) {
	s := setup(t)
	add(t, s, Draft{Title: "before"}, AddMode{})
	id := add(t, s, Draft{Title: "after"}, AddMode{Update: "m1"}).EventID
	for i := range 10 {
		next, err := s.Undo(ctx, id, "you")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Undo(ctx, id, "you"); !errors.Is(err, ErrAlreadyUndone) {
			t.Fatalf("undoing the same change twice gave %v", err)
		}
		want := []string{"before", "after"}[i%2]
		if got := get(t, s, "m1").Title; got != want {
			t.Fatalf("round %d: %q, want %q", i, got, want)
		}
		id = next
	}
}

func TestUndoRefusesToLoseALaterEdit(t *testing.T) {
	s := setup(t)
	add(t, s, Draft{Title: "A"}, AddMode{})
	early := add(t, s, Draft{Title: "B"}, AddMode{Update: "m1"}).EventID
	add(t, s, Draft{Title: "C"}, AddMode{Update: "m1"})
	before := get(t, s, "m1")
	if _, err := s.Undo(ctx, early, "you"); !errors.Is(err, ErrChangedLater) {
		t.Fatalf("got %v", err)
	}
	if get(t, s, "m1") != before {
		t.Fatal("a refused undo changed something")
	}
}

func TestReadingIsNotAChange(t *testing.T) {
	s := setup(t)
	id := add(t, s, Draft{Title: "A"}, AddMode{}).EventID
	if err := s.MarkUsed(ctx, []string{get(t, s, "m1").ID}, Reader{"claude", "app"}); err != nil {
		t.Fatal(err)
	}
	if got := get(t, s, "m1").Uses; got != 1 {
		t.Fatalf("uses = %d", got)
	}
	if _, err := s.Undo(ctx, id, "you"); err != nil {
		t.Fatal(err)
	}
}

func TestComingBackAsADuplicateIsRefused(t *testing.T) {
	s := setup(t)
	add(t, s, Draft{Title: "A"}, AddMode{})
	id, _ := s.Archive(ctx, "m1", "you")
	add(t, s, Draft{Title: "A"}, AddMode{})
	if _, err := s.Undo(ctx, id, "you"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("undo gave %v", err)
	}
	if _, err := s.Restore(ctx, "m1", "you"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("restore gave %v", err)
	}
}

func TestEditNeedsTheLatestVersion(t *testing.T) {
	s := setup(t)
	add(t, s, Draft{Title: "A"}, AddMode{})
	rev := get(t, s, "m1").Rev()
	if _, err := s.Edit(ctx, "m1", rev, "B", "body", "you"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(ctx, "m1", rev, "C", "", "you"); !errors.Is(err, ErrChanged) {
		t.Fatalf("got %v", err)
	}
	if got := get(t, s, "m1"); got.Title != "B" || got.Body != "body" {
		t.Fatalf("got %+v", got)
	}
}

func TestDoingNothingLeavesNoTrace(t *testing.T) {
	s := setup(t)
	add(t, s, Draft{Title: "A"}, AddMode{})
	if id, err := s.Pin(ctx, "m1", false, "you"); err != nil || id != 0 {
		t.Fatalf("got %d, %v", id, err)
	}
}
