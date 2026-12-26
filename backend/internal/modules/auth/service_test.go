package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"homelabs/internal/platform/sqlite"
)

func fixture(t *testing.T) *Service {
	t.Helper()
	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "panel"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return New(store)
}

func TestFirstFactor(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	ip := netip.MustParseAddr("192.0.2.1")
	password := []byte(rand.Text())
	if err := s.Setup(ctx, "Owner", password[:8]); !errors.Is(err, ErrInvalid) {
		t.Fatal("short password accepted")
	}
	if err := s.Setup(ctx, "Owner", password); err != nil {
		t.Fatal(err)
	}
	if err := s.CanSetup(ctx, "another"); !errors.Is(err, ErrInitialized) {
		t.Fatal("setup still available")
	}
	if err := s.Setup(ctx, "another", password); !errors.Is(err, ErrInitialized) {
		t.Fatal("duplicate setup")
	}
	at := time.Now()
	s.now = func() time.Time { return at }
	for _, name := range []string{"missing", "owner"} {
		id, err := s.VerifyPassword(ctx, name, []byte(rand.Text()), ip)
		if id != "" || !errors.Is(err, ErrDenied) {
			t.Fatal("inconsistent denial")
		}
	}
	var delay Backoff
	if _, err := s.VerifyPassword(ctx, "OWNER", password, ip); !errors.Is(err, ErrLimited) || !errors.As(err, &delay) || delay.Seconds != 1 {
		t.Fatal("missing backoff")
	}
	at = at.Add(time.Second)
	id, err := s.VerifyPassword(ctx, "OWNER", password, ip)
	if err != nil || id == "" {
		t.Fatal("first factor rejected", err)
	}
}

func TestThrottle(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	at := time.Now()
	attempt := func(account, ip string) error {
		return s.store.Transaction(ctx, func(tx *sql.Tx) error {
			return reserve(ctx, tx, account, ip, at)
		})
	}
	for i := range 5 {
		if err := attempt("owner", "192.0.2.1"); err != nil {
			t.Fatal(err)
		}
		at = at.Add(time.Second << i)
	}
	if !errors.Is(attempt("owner", "192.0.2.2"), ErrLimited) ||
		!errors.Is(attempt("other", "192.0.2.1"), ErrLimited) {
		t.Fatal("account or IP limit missing")
	}
	for range 115 {
		if err := attempt(rand.Text(), rand.Text()); err != nil {
			t.Fatal(err)
		}
	}
	if !errors.Is(attempt("other", "192.0.2.3"), ErrLimited) {
		t.Fatal("global limit missing")
	}
	at = at.Add(15 * time.Minute)
	if err := attempt("owner", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
}

func TestHashCapacity(t *testing.T) {
	for range 2 {
		if err := acquire(context.Background()); err != nil {
			t.Fatal(err)
		}
		defer func() { <-slots }()
	}
	if !errors.Is(acquire(t.Context()), ErrBusy) {
		t.Fatal("overload not rejected")
	}
}

func TestThrottleSurvivesRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "panel")
	ctx := t.Context()
	store, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	first := New(store)
	first.now = func() time.Time { return at }
	ip := netip.MustParseAddr("::ffff:192.0.2.5")
	_, err = first.VerifyPassword(ctx, "Owner", []byte(rand.Text()), ip)
	if !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	next := New(store)
	next.now = first.now
	if _, err := next.VerifyPassword(ctx, "owner", []byte(rand.Text()), ip.Unmap()); !errors.Is(err, ErrLimited) {
		t.Fatal("restart lost throttle")
	}
}

func BenchmarkFirstFactor(b *testing.B) {
	ctx := b.Context()
	store, err := sqlite.Open(ctx, filepath.Join(b.TempDir(), "panel"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	s := New(store)
	password := []byte(rand.Text())
	if err := s.Setup(ctx, "owner", password); err != nil {
		b.Fatal(err)
	}
	at := time.Now()
	s.now = func() time.Time { return at }
	ip := netip.MustParseAddr("192.0.2.1")
	for b.Loop() {
		at = at.Add(16 * time.Minute)
		if _, err := s.VerifyPassword(ctx, "owner", password, ip); err != nil {
			b.Fatal(err)
		}
	}
}
