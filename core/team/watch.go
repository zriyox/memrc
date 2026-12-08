package team

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Watch syncs whenever something changes, until ctx is done. told is called
// after each time that something came in.
func (s *Service) Watch(ctx context.Context, told func()) {
	for ctx.Err() == nil {
		all, err := s.Teams(ctx)
		if err != nil || len(all) == 0 {
			wait(ctx, time.Second)
			continue
		}
		round, cancel := context.WithCancel(ctx)
		for _, t := range all {
			go s.watchOne(round, t.ID, told)
		}
		// Start over if teams or shared projects change.
		was := s.shape(ctx)
		for ctx.Err() == nil && s.shape(ctx) == was {
			wait(ctx, time.Second)
		}
		cancel()
	}
}

func (s *Service) watchOne(ctx context.Context, id string, told func()) {
	for pause := time.Second; ctx.Err() == nil; pause = min(2*pause, 30*time.Second) {
		start := time.Now()
		err := s.listen(ctx, id, told)
		if err != nil && time.Since(start) > 30*time.Second {
			pause = time.Second // it was fine for a while
		}
		wait(ctx, pause)
	}
}

func (s *Service) listen(ctx context.Context, id string, told func()) error {
	were := ""
	catchUp := func() error {
		t, err := teamByID(ctx, s.db.Read(), id)
		if err != nil {
			return err
		}
		var r Report
		err = s.syncTeam(ctx, t, &r)
		are := were
		if err == nil {
			are, err = s.roll(ctx, id)
		}
		if r.Received > 0 || are != were {
			were = are
			told()
		}
		return err
	}
	if err := catchUp(); err != nil {
		return err
	}
	t, err := teamByID(ctx, s.db.Read(), id)
	if err != nil {
		return err
	}
	in, err := s.position(ctx, t)
	if err != nil {
		return err
	}
	c, err := s.client(t)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Watch(ctx, in, func() { _ = catchUp() })
}

// roll asks who's in a team, what they're called now and who's online.
func (s *Service) roll(ctx context.Context, id string) (string, error) {
	var all []Member
	if err := s.Ask(ctx, id, "GET", "/v1/members", nil, &all); err != nil {
		return "", err
	}
	if err := s.db.Tx(ctx, func(tx *sql.Tx) error { return setMembers(ctx, tx, id, all) }); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, m := range all {
		fmt.Fprintf(&b, "%s %q %q %t %t\n", m.ID, m.Name, m.Note, m.Admin, m.Online)
	}
	return b.String(), nil
}

// shape changes when there's something else to watch.
func (s *Service) shape(ctx context.Context) string {
	var b strings.Builder
	all, _ := s.Teams(ctx)
	for _, t := range all {
		b.WriteString(t.ID + t.URL + "\n")
	}
	mine, _ := s.Repos(ctx)
	for _, r := range mine {
		b.WriteString(r.TeamID + r.ID + "\n")
	}
	return b.String()
}

func wait(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
