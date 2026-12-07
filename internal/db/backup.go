package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const dailyPattern = "memrc-????-??-??.db"

// BackupDaily copies the database into dir once a day and keeps the newest few.
// It reports whether today's copy was made just now.
func (d *DB) BackupDaily(ctx context.Context, dir string, keep int) (made bool, err error) {
	if d.readOnly {
		return false, nil
	}
	target := filepath.Join(dir, "memrc-"+time.Now().Format("2006-01-02")+".db")
	if _, err := os.Stat(target); err == nil {
		return false, nil
	}
	if err := d.backupTo(ctx, target); err != nil {
		return false, err
	}
	for _, old := range olderThan(dir, keep) {
		os.Remove(old)
	}
	return true, nil
}

// Backups lists the daily copies in dir, newest first.
func Backups(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var found []string
	for _, e := range entries {
		if ok, _ := filepath.Match(dailyPattern, e.Name()); ok {
			found = append(found, filepath.Join(dir, e.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(found)))
	return found
}

func olderThan(dir string, keep int) []string {
	all := Backups(dir)
	if keep < 1 || len(all) <= keep {
		return nil
	}
	return all[keep:]
}

// backupTo writes a full copy to target. Readers never see half a file.
func (d *DB) backupTo(ctx context.Context, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", target, os.Getpid())
	os.Remove(tmp)
	defer os.Remove(tmp)
	if _, err := d.sql.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		return Explain(err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// Check asks SQLite whether the file is sound. It returns "ok" or a complaint.
func (d *DB) Check(ctx context.Context) (string, error) {
	var answer string
	err := d.sql.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&answer)
	return answer, Explain(err)
}
