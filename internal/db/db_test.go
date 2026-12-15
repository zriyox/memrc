package db

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

var ctx = context.Background()

const addProject = "INSERT INTO project (id, name, created_at) VALUES (?, 'p', 0)"

func mustOpen(t *testing.T, path string) *DB {
	t.Helper()
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func insert(t *testing.T, d *DB, id string) {
	t.Helper()
	err := d.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, addProject, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, d *DB) (n int) {
	t.Helper()
	if err := d.Read().QueryRowContext(ctx, "SELECT count(*) FROM project").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRestoringABackupBringsDataBack(t *testing.T) {
	dir := t.TempDir()
	path, backups := filepath.Join(dir, "memrc.db"), filepath.Join(dir, "backup")
	d := mustOpen(t, path)
	insert(t, d, "kept")
	if made, err := d.BackupDaily(ctx, backups, 7); err != nil || !made {
		t.Fatalf("first backup: made=%v err=%v", made, err)
	}
	if made, err := d.BackupDaily(ctx, backups, 7); err != nil || made {
		t.Fatalf("second backup the same day: made=%v err=%v", made, err)
	}
	insert(t, d, "after the backup")
	d.Close()

	copyFile(t, Backups(backups)[0], path)
	if got := count(t, mustOpen(t, path)); got != 1 {
		t.Fatalf("after restoring there are %d rows, want 1", got)
	}
}

func TestOldBackupsArePruned(t *testing.T) {
	dir := t.TempDir()
	d := mustOpen(t, filepath.Join(dir, "memrc.db"))
	for _, day := range []string{"2020-01-01", "2020-01-02", "2020-01-03"} {
		os.WriteFile(filepath.Join(dir, "memrc-"+day+".db"), nil, 0o600)
	}
	os.WriteFile(filepath.Join(dir, "mine.db"), nil, 0o600)
	if _, err := d.BackupDaily(ctx, dir, 2); err != nil {
		t.Fatal(err)
	}
	if got := Backups(dir); len(got) != 2 || filepath.Base(got[1]) != "memrc-2020-01-03.db" {
		t.Fatalf("kept %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "mine.db")); err != nil {
		t.Fatal("pruning removed a file that isn't a daily backup")
	}
}

func TestFailedUpgradeChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memrc.db")
	d := mustOpen(t, path)
	insert(t, d, "kept")
	d.Close()

	steps, _ := migrations(migrationFiles)
	bad := append(append([]string{}, steps...), "CREATE TABLE extra (x); INSERT INTO nowhere VALUES (1);")
	if _, err := open(path, bad); err == nil {
		t.Fatal("a broken upgrade was accepted")
	}

	again := mustOpen(t, path)
	if got := count(t, again); got != 1 {
		t.Fatalf("%d rows after a failed upgrade, want 1", got)
	}
	if _, err := again.Read().ExecContext(ctx, "SELECT 1 FROM extra"); err == nil {
		t.Fatal("half of the failed upgrade stayed behind")
	}
}

func TestOldProgramRefusesNewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memrc.db")
	steps, _ := migrations(migrationFiles)
	newer, err := open(path, append(append([]string{}, steps...), "CREATE TABLE later (x)"))
	if err != nil {
		t.Fatal(err)
	}
	newer.Close()
	before, _ := os.ReadFile(path)
	if _, err := Open(path); !errors.Is(err, ErrNewerDB) {
		t.Fatalf("got %v, want ErrNewerDB", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("the newer database was changed")
	}
}

// A build from a branch had upgraded people's data to 11 before a release knew
// of it, and the release refused to open it.
func TestDataAtVersion11Opens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memrc.db")
	d := mustOpen(t, path)
	insert(t, d, "kept")
	if err := d.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "PRAGMA user_version = 11")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	again := mustOpen(t, path)
	if got := count(t, again); got != 1 {
		t.Fatalf("%d rows, want 1", got)
	}
	if _, err := again.Read().ExecContext(ctx, "SELECT merged_into FROM project"); err != nil {
		t.Fatal(err)
	}
}

func TestDamagedFileIsReportedAndLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memrc.db")
	junk := []byte("this is not a database, but it is long enough to look like one could be here")
	os.WriteFile(path, junk, 0o600)
	if _, err := Open(path); !errors.Is(err, ErrDamaged) {
		t.Fatalf("got %v, want ErrDamaged", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(junk) {
		t.Fatal("the damaged file was changed")
	}
}

func TestReadOnlyFileOpensForReading(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memrc.db")
	d := mustOpen(t, path)
	insert(t, d, "kept")
	d.Close()
	os.Chmod(path, 0o400)
	os.Chmod(dir, 0o500)
	t.Cleanup(func() { os.Chmod(dir, 0o700) })

	ro := mustOpen(t, path)
	if !ro.ReadOnly() || count(t, ro) != 1 {
		t.Fatalf("readOnly=%v", ro.ReadOnly())
	}
	if err := ro.Tx(ctx, func(*sql.Tx) error { return nil }); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("writing gave %v, want ErrReadOnly", err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
}
