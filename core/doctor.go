package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zriyox/memrc/core/memory"
	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/home"
)

// Finding is one line of a checkup.
type Finding struct {
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

// Doctor looks for anything wrong.
func (a *App) Doctor(ctx context.Context) ([]Finding, error) {
	var out []Finding
	good := func(f string, v ...any) { out = append(out, Finding{true, fmt.Sprintf(f, v...)}) }
	bad := func(f string, v ...any) { out = append(out, Finding{false, fmt.Sprintf(f, v...)}) }

	answer, err := a.DB.Check(ctx)
	if err != nil {
		return nil, err
	}
	if answer == "ok" {
		good("database is sound")
	} else {
		bad("database: %s", answer)
	}
	if a.DB.ReadOnly() {
		bad("can't write from here, probably because this is a sandbox")
	}
	report, err := a.Sync(ctx)
	if err != nil {
		return nil, err
	}
	all, err := a.Memories.List(ctx, memory.Filter{})
	if err != nil {
		return nil, err
	}
	good("memories: %d", len(all))
	dirs, err := a.Memories.ClaudeDirs(ctx)
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			bad("Claude folder is missing, so its memories were kept as they are: %s", dir)
		} else {
			good("reading Claude's memories in %s", dir)
		}
	}
	for _, dir := range report.Vanished {
		bad("most files disappeared from %s. Nothing was archived. If that was on purpose, archive them with memrc archive", dir)
	}
	for _, path := range report.Unreadable {
		bad("can't read %s", path)
	}
	for _, path := range report.Repeats {
		good("skipped, it repeats another: %s", path)
	}
	if err := a.lost(ctx, all, good); err != nil {
		return nil, err
	}
	if stuck, _ := filepath.Glob(filepath.Join(home.Inbox(), "*.bad")); len(stuck) > 0 {
		bad("%d notes from sandboxes couldn't be stored; they're in %s", len(stuck), home.Inbox())
	}
	if backups := db.Backups(a.BackupDir()); len(backups) > 0 {
		good("last backup: %s", backups[0])
	}
	return out, nil
}

// lost counts memories from Claude folders nobody has matched to a project yet.
// That sorts itself out the first time memrc runs in the right folder.
func (a *App) lost(ctx context.Context, all []memory.Memory, good func(string, ...any)) error {
	projects, err := a.Projects.List(ctx)
	if err != nil {
		return err
	}
	unseen, n := map[string]bool{}, 0
	for _, p := range projects {
		unseen[p.ID] = p.Root == ""
	}
	for _, m := range all {
		if unseen[m.ProjectID] {
			n++
		}
	}
	if n > 0 {
		good("%d of them are from folders memrc hasn't run in yet, so for now they only turn up in searches", n)
	}
	return nil
}
