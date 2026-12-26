package sqlite

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func openStore(t *testing.T, dir string) *Store {
	t.Helper()
	store, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestPanelSnapshot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "panel #1")
	s := openStore(t, dir)
	ctx := t.Context()
	err := s.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO settings(key,value) VALUES ('locale','id-ID')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("abort")
	err = s.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM settings"); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO settings(key,value) VALUES ('password','invalid')"); err == nil {
		t.Fatal("unexpected setting accepted")
	}
	path, err := s.Backup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DELETE FROM settings"); err != nil {
		t.Fatal(err)
	}
	restore := filepath.Join(t.TempDir(), "restore")
	if err := os.Mkdir(restore, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(restore, "panel.db")); err != nil {
		t.Fatal(err)
	}
	copy := openStore(t, restore)
	for query, want := range map[string]string{
		"PRAGMA integrity_check":                 "ok",
		"PRAGMA foreign_keys":                    "1",
		"SELECT value FROM settings":             "id-ID",
		"SELECT count(*) FROM schema_migrations": "16",
	} {
		var got string
		if err := copy.db.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: %s %v", query, got, err)
		}
	}
}

func TestUpgrade(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "panel")
	s := openStore(t, dir)
	if _, err := s.db.Exec(`DROP TRIGGER archive_role_change; DROP TABLE volume_activity; DROP TABLE volume_guard; DROP TABLE archive_reviews; DROP TABLE archive_runs; DROP TABLE archive_plans; DROP TABLE archive_permissions; DROP TABLE backup_repositories; DROP TABLE db_connections; DROP TRIGGER deployment_result; DROP INDEX single_deploy; DROP TABLE deployments;
		DROP TRIGGER finish_deferred; DROP TABLE pending_totp; DROP TABLE deferred_totp;
		DROP TABLE application_inventory; DROP TABLE approved_volumes; DROP TABLE panel_profile;
		DELETE FROM schema_migrations WHERE version>=8`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openStore(t, dir)
	files, err := filepath.Glob(filepath.Join(dir, "panel-*.db"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected upgrade snapshot: %v %v", files, err)
	}
	if _, err := s.db.Exec("INSERT INTO schema_migrations(version) VALUES (17)"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(t.Context(), dir); err == nil {
		t.Fatal("newer schema accepted")
	}
}

func TestUnsafeDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir); err == nil {
		t.Fatal("public directory accepted")
	}
}

func TestFailedUpgradeRollback(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "panel")
	s := openStore(t, dir)
	if _, err := s.db.Exec(`DROP TABLE panel_profile;
		DELETE FROM schema_migrations WHERE version=16;
		INSERT INTO settings(key,value) VALUES('timezone','UTC');
		CREATE TRIGGER fail_upgrade BEFORE INSERT ON schema_migrations
		BEGIN SELECT RAISE(ABORT,'fixture'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(t.Context()); err == nil {
		t.Fatal("expected migration error")
	}
	files, err := filepath.Glob(filepath.Join(dir, "panel-*.db"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	snapshot, err := sql.Open("sqlite", files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	for _, db := range []*sql.DB{s.db, snapshot} {
		for q, want := range map[string]string{
			"PRAGMA integrity_check":                                        "ok",
			"SELECT max(version) FROM schema_migrations":                    "15",
			"SELECT count(*) FROM sqlite_schema WHERE name='panel_profile'": "0",
			"SELECT value FROM settings WHERE key='timezone'":               "UTC",
		} {
			var got string
			if err = db.QueryRow(q).Scan(&got); err != nil || got != want {
				t.Fatal(q, got, err)
			}
		}
	}
	if _, err = s.db.Exec("DROP TRIGGER fail_upgrade"); err != nil {
		t.Fatal(err)
	}
	if err = s.migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
}
