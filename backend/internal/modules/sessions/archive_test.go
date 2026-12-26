package sessions

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/backup"
)

func TestRepositoryEvidence(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	ref := backup.Reference{Repository: backup.Repository{ID: "safe", Days: 30}, Target: strings.Repeat("a", 64)}
	writes := 0
	fail := false
	read := func(_ context.Context, target string) (backup.Reference, error) {
		if target == "" {
			return ref, nil
		}
		writes++
		if target != ref.Target || fail {
			return backup.Reference{}, errors.New("offline")
		}
		result := ref
		result.Checked = f.at.Unix()
		result.Until = f.at.AddDate(0, 0, 30).Unix()
		result.Bytes = 66000
		return result, nil
	}
	if _, err := f.Repository(ctx, token, "safe", true, read); !errors.Is(err, ErrForbidden) || writes != 0 {
		t.Fatal("reauth")
	}
	f.at = f.at.Add(time.Minute)
	token, err := f.Reauth(ctx, token, f.pass, otpCode(t, f.seed, f.at), netip.MustParseAddr("127.0.0.2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Repository(ctx, token, "safe", true, read); err != nil {
		t.Fatal(err)
	}
	if _, err = f.Repository(ctx, token, "safe", false, read); !errors.Is(err, auth.ErrLimited) || writes != 1 {
		t.Fatal("rate limit")
	}
	if current, e := f.Repository(ctx, token, "", false, read); e != nil || !current.Registered || current.Bytes != 66000 {
		t.Fatal("evidence", e)
	}
	f.at = f.at.Add(time.Minute)
	fail = true
	if _, err = f.Repository(ctx, token, "safe", false, read); err == nil {
		t.Fatal("offline")
	}
	if current, e := f.Repository(ctx, token, "", false, read); e != nil || current.Until != 0 {
		t.Fatal("stale evidence")
	}
	ref.Target = strings.Repeat("b", 64)
	if current, e := f.Repository(ctx, token, "", false, read); e != nil || current.Registered {
		t.Fatal("target change")
	}
}
