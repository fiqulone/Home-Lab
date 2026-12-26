package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"homelabs/internal/modules/auth"
)

type Setup struct {
	mu                   sync.Mutex
	service              *Service
	until                time.Time
	local, cookie        [32]byte
	username, seed, path string
	failures             int
	direct               bool
}

func (s *Service) WebSetup(dir string) *Setup {
	w := &Setup{service: s, path: filepath.Join(dir, "setup-code")}
	if s.auth.CanSetup(context.Background(), "admin") != nil {
		return w
	}
	if raw := os.Getenv("HOMELABS_DIRECT_SETUP_UNTIL"); raw != "" {
		end, err := time.Parse(time.RFC3339, raw)
		remaining := end.Sub(s.now())
		if err == nil && remaining > 0 && remaining <= 15*time.Minute {
			w.direct = true
			w.until = end
			time.AfterFunc(remaining, w.expire)
			return w
		}
	}
	code := rand.Text()
	f, err := os.CreateTemp(dir, ".setup-*")
	if err != nil {
		return w
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(code + "\n")
	if f.Close() != nil || err != nil || os.Rename(f.Name(), w.path) != nil {
		return w
	}
	w.local = sha256.Sum256([]byte(code))
	w.until = s.now().Add(15 * time.Minute)
	time.AfterFunc(15*time.Minute, w.expire)
	return w
}

func (w *Setup) Direct() bool { return w.direct }

func (w *Setup) expire() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.close()
}

func (w *Setup) close() {
	if !w.until.IsZero() {
		if b, err := os.ReadFile(w.path); err == nil && len(b) > 0 && sha256.Sum256(b[:len(b)-1]) == w.local {
			os.Remove(w.path)
		}
	}
	w.until = time.Time{}
	w.local, w.cookie = [32]byte{}, [32]byte{}
	w.username, w.seed = "", ""
}

func (w *Setup) check(ctx context.Context) error {
	if err := w.service.auth.CanSetup(ctx, "admin"); err != nil {
		if errors.Is(err, auth.ErrInitialized) {
			w.close()
		}
		return err
	}
	if !w.service.now().Before(w.until) {
		w.close()
		return auth.ErrLimited
	}
	return nil
}

func (w *Setup) Status(ctx context.Context) (bool, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch err := w.check(ctx); err {
	case nil:
		return true, true, nil
	case auth.ErrInitialized:
		return false, false, nil
	case auth.ErrLimited:
		return true, false, nil
	default:
		return false, false, err
	}
}

func (w *Setup) fail() error {
	w.failures++
	if w.failures >= 5 {
		w.close()
		return auth.ErrLimited
	}
	return auth.ErrDenied
}

func (w *Setup) Start(ctx context.Context, name, local string) (string, string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.check(ctx); err != nil {
		return "", "", err
	}
	digest := sha256.Sum256([]byte(local))
	if !w.direct && subtle.ConstantTimeCompare(digest[:], w.local[:]) != 1 {
		return "", "", w.fail()
	}
	if err := w.service.auth.CanSetup(ctx, name); err != nil {
		return "", "", err
	}
	seed, err := auth.NewSeed(name)
	if err != nil {
		return "", "", err
	}
	token, d := issue()
	w.cookie = [32]byte(d)
	w.seed, w.username = seed, name
	return token, seed, nil
}

func (w *Setup) Confirm(ctx context.Context, token string, password []byte, code string, skip bool) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.check(ctx); err != nil {
		return nil, err
	}
	if w.seed == "" || subtle.ConstantTimeCompare(w.cookie[:], hash(token)) != 1 {
		return nil, w.fail()
	}
	if skip {
		if code != "" {
			return nil, auth.ErrInvalid
		}
		err := w.service.auth.SetupDeferred(ctx, w.username, password)
		if err == nil {
			w.close()
		}
		return []string{}, err
	}
	codes, err := w.service.auth.SetupMFA(ctx, w.service.factors, w.username, password, w.seed, code)
	if errors.Is(err, auth.ErrDenied) {
		return nil, w.fail()
	}
	if err == nil || errors.Is(err, auth.ErrInitialized) {
		w.close()
	}
	return codes, err
}
