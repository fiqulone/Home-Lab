package sessions

import (
	"context"
	"errors"
	"homelabs/internal/modules/terminal"
	"testing"
	"time"
)

func TestTerminalScope(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	calls := 0
	revoke := false
	read := func(context.Context) ([]terminal.Target, error) {
		calls++
		if revoke {
			f.archiveSQL(t, "DELETE FROM resource_grants WHERE kind='terminal'")
		}
		return []terminal.Target{{Name: "demo"}, {Name: "private"}}, nil
	}
	if _, err := f.TerminalTargets(ctx, token, read); !errors.Is(err, ErrForbidden) || calls != 0 {
		t.Fatal("missing reauth", err)
	}
	token = f.stepUp(t, token)
	f.archiveSQL(t, `INSERT INTO resource_grants VALUES (?,'container','demo','','read',?)`, f.id, f.at.Add(time.Hour).Unix())
	if list, err := f.TerminalTargets(ctx, token, read); err != nil || len(list) != 0 || calls != 0 {
		t.Fatal("missing connect", err)
	}
	f.archiveSQL(t, `INSERT INTO resource_grants VALUES (?,'terminal','demo','','connect',?)`, f.id, f.at.Add(time.Hour).Unix())
	if list, err := f.TerminalTargets(ctx, token, read); err != nil || len(list) != 1 || list[0].Name != "demo" {
		t.Fatal("scope", err)
	}
	revoke = true
	if list, err := f.TerminalTargets(ctx, token, read); err != nil || len(list) != 0 {
		t.Fatal("revoked during inventory", err)
	}
	f.at = f.at.Add(5 * time.Minute)
	if _, err := f.TerminalTargets(ctx, token, read); !errors.Is(err, ErrForbidden) {
		t.Fatal("expired reauth", err)
	}
}
