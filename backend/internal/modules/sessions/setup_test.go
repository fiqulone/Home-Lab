package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"homelabs/internal/modules/auth"
	"homelabs/internal/platform/sqlite"
)

func TestDirectSetupDeadline(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "state")
	store, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := New(store, nil)
	now := time.Now()
	s.now = func() time.Time { return now }
	t.Setenv("HOMELABS_DIRECT_SETUP_UNTIL", now.Add(10*time.Minute).Format(time.RFC3339))
	w := s.WebSetup(dir)
	if _, _, err := w.Start(ctx, "owner", ""); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Minute)
	if _, _, err := w.Start(ctx, "owner", ""); !errors.Is(err, auth.ErrLimited) {
		t.Fatal("expired direct setup", err)
	}
	if _, _, err := s.WebSetup(dir).Start(ctx, "owner", ""); !errors.Is(err, auth.ErrDenied) {
		t.Fatal("restart reopened direct setup", err)
	}
}

func TestSetupWindow(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "state")
	store, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := New(store, nil)
	at := time.Now()
	s.now = func() time.Time { return at }
	w := s.WebSetup(dir)
	path := filepath.Join(dir, "setup-code")
	info, err := os.Stat(path)
	if err != nil || info.Mode() != 0600 {
		t.Fatal("setup code permissions", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	at = at.Add(15 * time.Minute)
	if _, _, err := w.Start(ctx, "owner", strings.TrimSpace(string(b))); !errors.Is(err, auth.ErrLimited) {
		t.Fatal("expired setup", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired code retained")
	}
	w = s.WebSetup(dir)
	for range 5 {
		w.Start(ctx, "owner", "bad")
	}
	if required, open, err := w.Status(ctx); err != nil || !required || open {
		t.Fatal("attempt limit", err)
	}
}
