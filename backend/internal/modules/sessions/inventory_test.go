package sessions

import (
	"database/sql"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"homelabs/internal/modules/storage"
)

func TestRegistryAndKits(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t)
	token := f.login(t)
	const uuid = "aaaa-bbbb"
	inv := storage.Inventory{Items: []storage.Observation{{Device: storage.Device{UUID: uuid, Status: "unregistered", Eligible: true, Filesystem: "ext4", Capacity: 900}}}}
	read := func() (storage.Inventory, error) { return inv, nil }
	dir := t.TempDir()
	register := func(remove bool) error { return f.register(ctx, token, uuid, remove, read, dir) }
	exec := func(q string, args ...any) {
		t.Helper()
		if err := f.store.Transaction(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO resource_grants VALUES (?,'volume',?,'','manage',?)", f.id, uuid, f.at.Add(time.Hour).Unix())
	if !errors.Is(register(false), ErrForbidden) {
		t.Fatal("missing step up")
	}
	f.at = f.at.Add(time.Minute)
	var err error
	token, err = f.Reauth(ctx, token, f.pass, otpCode(t, f.seed, f.at), netip.MustParseAddr("127.0.0.2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Register(ctx, token, "abcd", false, read); !errors.Is(err, ErrForbidden) {
		t.Fatal("unexpected grant", err)
	}
	exec(`CREATE TRIGGER no_registry_audit BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT,'audit failed'); END`)
	if register(false) == nil {
		t.Fatal("unaudited registration")
	}
	exec("DROP TRIGGER no_registry_audit")
	if err := register(false); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(register(false), ErrVolume) {
		t.Fatal("duplicate registration")
	}
	if info, err := os.Stat(filepath.Join(dir, "approved.json")); err != nil || info.Mode() != 0640 {
		t.Fatal("invalid permissions")
	}
	inv.Items = nil
	exec("INSERT INTO approved_volumes VALUES ('bbbb-cccc','/srv/private','external','ext4',900,1)")
	exec("INSERT INTO resource_grants VALUES (?,'volume','bbbb-cccc','','read',?)", f.id, f.at.Unix())
	list, err := f.Volumes(ctx, token, false, read)
	if err != nil || len(list) != 1 || list[0].UUID != uuid || list[0].Status != "missing" {
		t.Fatal("offline volume hidden", err)
	}
	exec("UPDATE resource_grants SET expires_at=? WHERE resource_id='bbbb-cccc'", f.at.Add(time.Minute).Unix())
	if _, err := f.ReadVolume(ctx, token, uuid); !errors.Is(err, ErrForbidden) {
		t.Fatal("manage allowed browsing", err)
	}
	if a, err := f.ReadVolume(ctx, token, "bbbb-cccc"); err != nil || a.Path != "/srv/private" {
		t.Fatal("read grant rejected", err)
	}
	list, err = f.Volumes(ctx, token, false, read)
	if err != nil || len(list) != 2 || list[1].UUID != "bbbb-cccc" || list[1].Eligible {
		t.Fatal("invalid external volume permissions", err)
	}
	if err := register(true); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(register(false), ErrForbidden) {
		t.Fatal("stale grant retained")
	}
	activity, err := f.Activity(ctx, token)
	if err != nil || len(activity.Events) < 2 || activity.Events[0].Action != "volume.unregister" || activity.Events[1].Action != "volume.register" {
		t.Fatal("audit missing", err)
	}
	for _, id := range []string{"allowed", "stale", "denied", "bad"} {
		link := "https://notes.home.arpa/"
		at := f.at
		if id == "bad" {
			link = "https://notes.home.arpa@other.example/"
		}
		if id == "stale" {
			at = at.Add(-time.Minute)
		}
		exec("INSERT INTO application_inventory VALUES(?,?,?,1,?)", id, id, link, at.Unix())
		if id != "denied" {
			exec("INSERT INTO resource_grants VALUES (?,'application',?,'','read',?)", f.id, id, f.at.Add(time.Minute).Unix())
		}
	}
	kits, err := f.Online(ctx, token)
	if err != nil || len(kits) != 1 || kits[0].ID != "allowed" {
		t.Fatal("inventory scope", err)
	}
}
