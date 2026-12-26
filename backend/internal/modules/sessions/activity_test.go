package sessions

import (
	"crypto/rand"
	"database/sql"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"homelabs/internal/modules/auth"
	"homelabs/internal/platform/secrets"
)

func TestRotateAndRecover(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	token := f.login(t)
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	raw := make([]byte, 32)
	rand.Read(raw)
	if err := os.WriteFile(filepath.Join(dir, "homelabs-totp-next"), raw, 0400); err != nil {
		t.Fatal(err)
	}
	next, err := secrets.LoadNext()
	if err != nil {
		t.Fatal(err)
	}
	old := f.factors
	replacement := auth.NewFactors(next)
	if err := replacement.CheckKeys(ctx, f.store, nil); err == nil {
		t.Fatal("wrong key accepted")
	}
	if err := old.CheckKeys(ctx, f.store, next); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Current(ctx, token); err == nil {
		t.Fatal("session survived rotation")
	}
	if err := old.CheckKeys(ctx, f.store, nil); err == nil {
		t.Fatal("old key accepted")
	}
	if err := replacement.CheckKeys(ctx, f.store, next); err == nil {
		t.Fatal("unchanged key accepted")
	}
	backup := filepath.Join(dir, "backup")
	if err := os.Mkdir(backup, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "homelabs-totp"), raw, 0400); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CREDENTIALS_DIRECTORY", backup)
	restored, err := secrets.LoadTOTP()
	if err != nil {
		t.Fatal(err)
	}
	f.factors = auth.NewFactors(restored)
	f.ip = netip.MustParseAddr("127.0.0.2")
	f.login(t)
}

func TestAuditAtomicity(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	token := f.login(t)
	exec := func(query string) error {
		return f.store.Transaction(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, query)
			return err
		})
	}
	for _, q := range []string{"DELETE FROM audit_events", "UPDATE audit_events SET actor='other'"} {
		if exec(q) == nil {
			t.Fatal("audit mutated")
		}
	}
	if err := exec(`CREATE TRIGGER unavailable BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT,'unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if err := exec("UPDATE users SET role='viewer'"); err == nil {
		t.Fatal("unaudited privilege change")
	}
	who, err := f.Current(ctx, token)
	if err != nil || who.Role != "administrator" {
		t.Fatal("missing rollback", err)
	}
	if err := exec("DROP TRIGGER unavailable"); err != nil {
		t.Fatal(err)
	}
	if err := exec(`INSERT INTO audit_events(actor,role,action,resource) VALUES('other','viewer','foreign','account')`); err != nil {
		t.Fatal(err)
	}
	activity, err := f.Activity(ctx, token)
	if err != nil || len(activity.Events) == 0 {
		t.Fatal("missing activity", err)
	}
	for _, event := range activity.Events {
		if event.Action == "foreign" {
			t.Fatal("foreign activity")
		}
	}
}
