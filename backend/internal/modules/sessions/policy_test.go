package sessions

import (
	"database/sql"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func TestRolePermissions(t *testing.T) {
	for _, tc := range []struct {
		kind, action            string
		viewer, operator, admin bool
	}{
		{"job", "read", true, true, true},
		{"job", "cancel", false, true, true},
		{"volume", "download", true, true, true},
		{"volume", "upload", false, true, true},
		{"database", "manage", false, false, true},
		{"database", "upload", false, false, false},
		{"application", "operate", false, true, true},
		{"container", "operate", false, true, true},
		{"terminal", "connect", false, true, true},
		{"unknown", "read", false, false, false},
	} {
		p := Permission{Kind: tc.kind, ID: "item", Action: tc.action}
		if p.allowed("viewer") != tc.viewer || p.allowed("operator") != tc.operator ||
			p.allowed("administrator") != tc.admin || p.allowed("unknown") {
			t.Fatalf("wrong role policy: %+v", tc)
		}
	}
}

func TestResourceGrants(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t)
	token := f.login(t)
	grant := func(user string, p Permission) {
		t.Helper()
		err := f.store.Transaction(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO resource_grants
				(user_id,kind,resource_id,object_id,action,expires_at) VALUES (?,?,?,?,?,?)`,
				user, p.Kind, p.ID, p.Object, p.Action, f.at.Add(10*time.Minute).Unix())
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(p Permission, want bool) {
		t.Helper()
		who, err := f.Authorize(ctx, token, p)
		if want && (err != nil || who.UserID != f.id) || !want && !errors.Is(err, ErrForbidden) {
			t.Fatalf("permission %+v want %t: %v", p, want, err)
		}
	}
	volume := Permission{Kind: "volume", ID: "disk1", Action: "download"}
	check(volume, false)
	grant(f.id, volume)
	check(volume, true)
	check(Permission{Kind: "volume", ID: "disk2", Action: "download"}, false)
	check(Permission{Kind: "volume", ID: "disk1", Action: "upload"}, false)
	object := Permission{Kind: "database_object", ID: "db1", Object: "table1", Action: "read"}
	grant(f.id, object)
	check(object, false)
	grant(f.id, Permission{Kind: "database", ID: "db1", Action: "read"})
	check(object, true)
	object.Object = "table2"
	check(object, false)
	manage := Permission{Kind: "database", ID: "db1", Action: "manage"}
	grant(f.id, manage)
	check(manage, false)
	f.at = f.at.Add(time.Minute)
	var err error
	token, err = f.Reauth(ctx, token, f.pass, otpCode(t, f.seed, f.at), netip.MustParseAddr("127.0.0.2"))
	if err != nil {
		t.Fatal(err)
	}
	check(manage, true)
	f.at = f.at.Add(5 * time.Minute)
	check(manage, false)
	f.at = f.at.Add(4 * time.Minute)
	check(volume, false)
}

func TestStreamRevoked(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	stream, cancel := f.Watch(ctx, token, Permission{Kind: "jobs", Action: "read"})
	defer cancel()
	if err := f.Revoke(ctx, token, "", false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stream.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("stream still open after logout")
	}
}

func TestJobOwnershipAndRole(t *testing.T) {
	for _, role := range []string{"viewer", "operator", "administrator"} {
		t.Run(role, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			err := f.store.Transaction(ctx, func(tx *sql.Tx) error {
				if role != "administrator" {
					if _, err := tx.ExecContext(ctx, "UPDATE users SET role=? WHERE id=?", role, f.id); err != nil {
						return err
					}
				}
				_, err := tx.ExecContext(ctx, `INSERT INTO jobs
					(id,actor,profile,request_key,state,progress,created_at,updated_at)
					VALUES ('own',?,'system','a','queued',0,datetime('now'),datetime('now')),
					       ('other','foreign','system','b','queued',0,datetime('now'),datetime('now'))`, f.id)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			token := f.login(t)
			p := Permission{Kind: "job", ID: "own", Action: "read"}
			if _, err := f.Authorize(ctx, token, p); err != nil {
				t.Fatal(err)
			}
			p.ID = "other"
			if _, err := f.Authorize(ctx, token, p); !errors.Is(err, sql.ErrNoRows) {
				t.Fatal("foreign job visible")
			}
			p.ID, p.Action = "own", "cancel"
			_, err = f.Authorize(ctx, token, p)
			if role == "viewer" && !errors.Is(err, ErrForbidden) || role != "viewer" && err != nil {
				t.Fatalf("incorrect cancellation policy: %v", err)
			}
		})
	}
}
