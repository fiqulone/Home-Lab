package sessions

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"homelabs/internal/modules/database"
)

func TestDatabaseRegistration(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t)
	token := f.login(t)
	online := true
	ref := database.Reference{Entry: database.Entry{ID: "demo", Engine: "sqlite", Online: &online}, Target: strings.Repeat("a", 64)}
	calls := 0
	read := func(context.Context, string) ([]database.Reference, error) {
		calls++
		return []database.Reference{ref}, nil
	}
	if _, err := f.Connections(ctx, token, "demo", false, read); !errors.Is(err, ErrForbidden) || calls > 0 {
		t.Fatal("unauthorized probe")
	}
	err := f.store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO resource_grants VALUES (?,'database','demo','','read',?),(?,'database','demo','','manage',?)`, f.id, f.at.Add(time.Hour).Unix(), f.id, f.at.Add(time.Hour).Unix())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Connections(ctx, token, "demo", true, read); !errors.Is(err, ErrForbidden) {
		t.Fatal("reauth missing")
	}
	f.at = f.at.Add(time.Minute)
	token, err = f.Reauth(ctx, token, f.pass, otpCode(t, f.seed, f.at), netip.MustParseAddr("127.0.0.2"))
	if err != nil {
		t.Fatal(err)
	}
	online = false
	if _, err = f.Connections(ctx, token, "demo", true, read); err == nil {
		t.Fatal("offline registration")
	}
	online = true
	entries, err := f.Connections(ctx, token, "demo", true, read)
	if err != nil || len(entries) != 1 || !entries[0].Registered {
		t.Fatal(err)
	}
	if target, err := f.DatabaseTarget(ctx, token, "demo"); err != nil || target != ref.Target {
		t.Fatal("target", err)
	}
	ops := 0
	run := func(context.Context, database.Request) (database.Result, error) {
		ops++
		return database.Result{Password: "never-log"}, nil
	}
	const key = "12345678-1234-4000-8000-000000000000"
	req := database.Request{ID: "demo", Action: "query", Input: database.Input{Name: "alpha", Object: "records"}}
	if _, err = f.DatabaseOperation(ctx, token, key, req, run); !errors.Is(err, ErrForbidden) || ops != 0 {
		t.Fatal("object grant missing")
	}
	req.Action = "credentials/reveal"
	req.Input = database.Input{Name: "alpha", Confirm: "alpha"}
	out, err := f.DatabaseOperation(ctx, token, key, req, run)
	if err != nil || out.JobID == "" || out.Password != "never-log" {
		t.Fatal("reveal", err)
	}
	if _, err = f.DatabaseOperation(ctx, token, key, req, run); err == nil || ops != 1 {
		t.Fatal("duplicate")
	}
	err = f.store.Transaction(ctx, func(tx *sql.Tx) error {
		var n int
		if e := tx.QueryRow(`SELECT count(*) FROM audit_events WHERE event_ref=? AND resource='demo:managed:alpha'`, out.JobID).Scan(&n); e != nil || n != 2 {
			t.Fatal("audit", n, e)
		}
		_, e := tx.Exec(`INSERT INTO resource_grants VALUES (?,'database_object','demo','managed:alpha','read',?)`, f.id, f.at.Add(time.Hour).Unix())
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	req.Action = "export"
	req.Input = database.Input{Name: "alpha", Object: "records"}
	if _, err = f.DatabaseOperation(ctx, token, "", req, run); err != nil {
		t.Fatal(err)
	}
	ref.Target = "second"
	entries, err = f.Connections(ctx, token, "", false, read)
	if err != nil || len(entries) != 1 || entries[0].Registered {
		t.Fatal("stale target")
	}
}
