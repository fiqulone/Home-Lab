package sessions

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"homelabs/internal/modules/auth"
	"homelabs/internal/platform/secrets"
	"homelabs/internal/platform/sqlite"
)

type fixture struct {
	*Service
	id       string
	seed     string
	pass     []byte
	ip       netip.Addr
	at       time.Time
	recovery []string
	path     string
}

func otpCode(t *testing.T, seed string, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCode(seed, at)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func newFixture(t *testing.T) *fixture {
	return makeFixture(t, false)
}

func makeFixture(t *testing.T, deferred bool) *fixture {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	t.Setenv("CREDENTIALS_DIRECTORY", dir)
	key := make([]byte, 32)
	rand.Read(key)
	if err := os.WriteFile(filepath.Join(dir, "homelabs-totp"), key, 0400); err != nil {
		t.Fatal(err)
	}
	aead, err := secrets.LoadTOTP()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "state")
	store, err := sqlite.Open(ctx, state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	f := &fixture{Service: New(store, auth.NewFactors(aead)), ip: netip.MustParseAddr("127.0.0.1"),
		path: filepath.Join(state, "panel.db"), pass: []byte(rand.Text())}
	if deferred {
		if err := f.auth.SetupDeferred(ctx, "owner", f.pass); err != nil {
			t.Fatal(err)
		}
		f.at = time.Now()
		f.now = func() time.Time { return f.at }
		return f
	}
	if err := f.auth.Setup(ctx, "owner", f.pass); err != nil {
		t.Fatal(err)
	}
	f.id, err = f.auth.VerifyPassword(ctx, "owner", f.pass, netip.IPv6Loopback())
	if err != nil {
		t.Fatal(err)
	}
	f.seed, err = auth.NewSeed("owner")
	if err != nil {
		t.Fatal(err)
	}
	f.at = time.Now()
	f.recovery, err = f.auth.Enroll(ctx, f.factors, f.id, f.seed, otpCode(t, f.seed, f.at), "")
	if err != nil || len(f.recovery) != 8 {
		t.Fatal("enrollment failed", err)
	}
	f.now = func() time.Time { return f.at }
	return f
}

func TestDeferredActivation(t *testing.T) {
	t.Setenv("HOMELABS_LOCAL_LOGIN_SUBNET", "192.168.1.0/24")
	ctx := t.Context()
	f := makeFixture(t, true)
	if _, _, err := f.Begin(ctx, "owner", f.pass, netip.MustParseAddr("192.0.2.1"), ""); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("remote password login", err)
	}
	login := func(address string) string {
		token, required, err := f.Begin(ctx, "owner", f.pass, netip.MustParseAddr(address), "")
		if err != nil || required {
			t.Fatal("deferred login", err)
		}
		return token
	}
	first := login("127.0.0.1")
	second := login("192.168.1.12")
	seed, err := f.StartTOTP(ctx, first, f.pass, netip.MustParseAddr("127.0.0.3"))
	if err != nil {
		t.Fatal(err)
	}
	code := otpCode(t, seed, f.at)
	if _, _, err := f.ConfirmTOTP(ctx, second, code); !errors.Is(err, ErrForbidden) {
		t.Fatal("session binding", err)
	}
	if _, _, err := f.ConfirmTOTP(ctx, first, "bad"); !errors.Is(err, ErrForbidden) {
		t.Fatal("invalid TOTP", err)
	}
	next, codes, err := f.ConfirmTOTP(ctx, first, code)
	if err != nil || len(codes) != 8 {
		t.Fatal("activation", err)
	}
	for _, token := range []string{first, second} {
		if _, err := f.Current(ctx, token); !errors.Is(err, auth.ErrDenied) {
			t.Fatal("stale session", err)
		}
	}
	if a, err := f.Activity(ctx, next); err != nil || !a.TOTP || a.RecoveryCount != 8 {
		t.Fatal("pending MFA", err)
	}
	if _, required, err := f.Begin(ctx, "owner", f.pass, netip.MustParseAddr("192.168.1.13"), ""); err != nil || !required {
		t.Fatal("MFA missing", err)
	}
}

func TestLocalLoginScope(t *testing.T) {
	for _, subnet := range []string{"", "invalid", "0.0.0.0/0", "192.168.0.0/16", "192.168.2.0/24", "192.168.1.1/24", "203.0.113.0/24"} {
		t.Setenv("HOMELABS_LOCAL_LOGIN_SUBNET", subnet)
		if localLogin(netip.MustParseAddr("192.168.1.12")) || localLogin(netip.MustParseAddr("203.0.113.12")) {
			t.Fatal(subnet)
		}
	}
}

func (f *fixture) begin(t *testing.T) string {
	t.Helper()
	token, required, err := f.Begin(t.Context(), "owner", f.pass, f.ip, "")
	if err == nil && !required {
		t.Fatal("MFA bypassed")
	}
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (f *fixture) login(t *testing.T) string {
	t.Helper()
	challenge := f.begin(t)
	f.at = f.at.Add(30 * time.Second)
	token, err := f.Complete(t.Context(), challenge, otpCode(t, f.seed, f.at), "", f.ip)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestMFAAndRecovery(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	challenge := f.begin(t)
	if _, err := f.Complete(ctx, challenge, otpCode(t, f.seed, f.at), "", f.ip); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("enrollment code reused")
	}
	f.at = f.at.Add(30 * time.Second)
	code := otpCode(t, f.seed, f.at)
	token, err := f.Complete(ctx, challenge, code, "", f.ip)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Complete(ctx, challenge, code, "", f.ip); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("challenge reused")
	}
	db, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{f.seed, f.recovery[0], challenge, token} {
		if bytes.Contains(db, []byte(secret)) {
			t.Fatal("raw secret persisted")
		}
	}
	next, err := auth.NewSeed("owner")
	if err != nil {
		t.Fatal(err)
	}
	confirm := otpCode(t, next, time.Now())
	for _, invalid := range []string{"", rand.Text()} {
		if _, err := f.auth.Enroll(ctx, f.factors, f.id, next, confirm, invalid); !errors.Is(err, auth.ErrDenied) {
			t.Fatal("invalid replacement")
		}
	}
	if _, err := f.auth.Enroll(ctx, f.factors, f.id, next, confirm, f.recovery[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Current(ctx, token); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("session survived recovery")
	}
	if _, err := f.auth.Enroll(ctx, f.factors, f.id, next, confirm, f.recovery[1]); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("old recovery set survived")
	}
}

func TestReauthentication(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	token := f.login(t)
	first, err := f.Current(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	f.at = f.at.Add(10 * time.Minute)
	current, err := f.Current(ctx, token)
	if err != nil || !first.IdleAt.Equal(current.IdleAt) {
		t.Fatal("background read extended idle limit")
	}
	next, err := f.Reauth(ctx, token, f.pass, otpCode(t, f.seed, f.at), netip.MustParseAddr("127.0.0.2"))
	if err != nil || next == token {
		t.Fatal("rotation failed", err)
	}
	if _, err := f.Current(ctx, token); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("old session still usable")
	}
	rotated, err := f.Current(ctx, next)
	if err != nil || !rotated.ExpiresAt.Equal(first.ExpiresAt) || !rotated.IdleAt.After(first.IdleAt) {
		t.Fatal("incorrect rotation deadline")
	}
	f.at = rotated.IdleAt
	if _, err := f.Current(ctx, next); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("idle expiry missed")
	}
}

func TestRevoke(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	first := f.login(t)
	f.ip = netip.MustParseAddr("127.0.0.2")
	second := f.login(t)
	entries, err := f.List(ctx, first)
	if err != nil || len(entries) != 2 {
		t.Fatal("session list", err)
	}
	if err := f.Revoke(ctx, first, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Current(ctx, second); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("other session survived")
	}
	if err := f.Revoke(ctx, first, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Current(ctx, first); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("logout failed")
	}
}

func TestChallengeBounds(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	challenge := f.begin(t)
	f.at = f.at.Add(30 * time.Second)
	for range 5 {
		if _, err := f.Complete(ctx, challenge, "", "", f.ip); !errors.Is(err, auth.ErrDenied) {
			t.Fatal("empty code accepted")
		}
	}
	if _, err := f.Complete(ctx, challenge, otpCode(t, f.seed, f.at), "", f.ip); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("attempt limit ignored")
	}
	f.ip = netip.MustParseAddr("127.0.0.2")
	challenge = f.begin(t)
	f.at = f.at.Add(ChallengeTTL)
	if _, err := f.Complete(ctx, challenge, otpCode(t, f.seed, f.at), "", f.ip); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("expired challenge accepted")
	}
}

func TestAbsoluteExpiry(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	for range 35 {
		f.at = f.at.Add(20 * time.Minute)
		if err := f.Revoke(ctx, token, "", true); err != nil {
			t.Fatal(err)
		}
	}
	f.at = f.at.Add(20 * time.Minute)
	if _, err := f.Current(ctx, token); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("absolute expiry missed")
	}
}

func TestRoleChange(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	err := f.store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE users SET role='operator' WHERE id=?", f.id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Current(ctx, token); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("role change left an active session")
	}
}
