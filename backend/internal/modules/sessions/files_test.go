package sessions

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/storage"
)

func TestFileJob(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	const key = "11111111-2222-4333-8444-555555555555"
	req := storage.Transfer{Volume: storage.Approved{UUID: "aaaa", Path: "/mnt/homelabs/aaaa", Manager: "panel", Filesystem: "ext4", Capacity: 900}, Change: storage.Change{Action: "upload", Path: "test.txt"}}
	exec := func(q string, args ...any) {
		if err := f.store.Transaction(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO approved_volumes VALUES ('aaaa','/mnt/homelabs/aaaa','panel','ext4',900,1)")
	grant := func(action string) {
		exec("INSERT INTO resource_grants VALUES (?,'volume','aaaa','',?,?)", f.id, action, f.at.Add(time.Hour).Unix())
	}
	grant("read")
	if _, err := f.BeginFile(ctx, token, key, req); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	grant("upload")
	grant("manage")
	req.Action = "trash"
	if _, err := f.BeginFile(ctx, token, key, req); !errors.Is(err, ErrForbidden) {
		t.Fatal("missing reauth", err)
	}
	req.Action = "upload"
	exec("CREATE TRIGGER no_audit BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT,'fail'); END")
	if _, err := f.BeginFile(ctx, token, key, req); err == nil {
		t.Fatal("missing audit")
	}
	exec("DROP TRIGGER no_audit")
	j, err := f.BeginFile(ctx, token, key, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.BeginFile(ctx, token, key, req); !errors.Is(err, jobs.ErrConflict) {
		t.Fatal(err)
	}
	if err := f.EndFile(j, true); err != nil {
		t.Fatal(err)
	}
	result, err := jobs.New(f.store).Get(ctx, f.id, j.ID)
	if err != nil || result.State != "success" || result.Progress != 100 {
		t.Fatal(result, err)
	}
}
