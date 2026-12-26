package sessions

import (
	"errors"
	"homelabs/internal/modules/network"
	"homelabs/internal/modules/settings"
	"testing"
)

func TestNetworkRollback(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	token := f.login(t)
	items := []network.Interface{{Name: "eth0", Up: true, Addresses: []string{"10.2.3.4/24"}}, {Name: "down", Addresses: []string{"10.2.3.5/24"}}}
	choice := settings.Selection{Name: "eth0", Revision: 1}
	apply := func(want error) {
		t.Helper()
		if _, _, err := f.Profile(ctx, token, nil, &choice, items); !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
	apply(ErrForbidden)
	token = f.stepUp(t, token)
	for _, name := range []string{"down", "host", "../dev", ""} {
		choice.Name = name
		apply(ErrProfile)
	}
	choice.Name = "eth0"
	apply(nil)
	apply(ErrRevision)
	p, name, err := f.Profile(ctx, token, nil, nil, nil)
	if err != nil || name != "eth0" || p.Revision != 2 {
		t.Fatal(p, name, err)
	}
	f.archiveSQL(t, `CREATE TRIGGER fail_audit BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT,'offline'); END`)
	choice = settings.Selection{Name: "auto", Revision: 2}
	if _, _, err = f.Profile(ctx, token, nil, &choice, items); err == nil {
		t.Fatal("missing audit")
	}
	change := p
	change.Alias = "new-host"
	change.Timezone = "UTC"
	if _, _, err = f.Profile(ctx, token, &change, nil, nil); err == nil {
		t.Fatal("missing audit")
	}
	if got, selected, e := f.Profile(ctx, token, nil, nil, nil); e != nil || selected != name || got != p {
		t.Fatal("rollback", got, selected, e)
	}
	f.archiveSQL(t, "DROP TRIGGER fail_audit")
	apply(nil)
}
