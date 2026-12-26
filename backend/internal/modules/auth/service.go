package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"homelabs/internal/platform/sqlite"
)

const (
	memory      = 64 * 1024
	iterations  = 3
	parallelism = 2
	maxPassword = 256
)

var (
	ErrDenied      = errors.New("invalid credentials")
	ErrBusy        = errors.New("authentication busy")
	ErrLimited     = errors.New("login throttled")
	ErrInitialized = errors.New("setup already completed")
	ErrInvalid     = errors.New("invalid setup input")
	username       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{2,63}$`)
	slots          = make(chan struct{}, 2)
)

type Service struct {
	store *sqlite.Store
	now   func() time.Time
}

func New(store *sqlite.Store) *Service {
	return &Service{store: store, now: time.Now}
}

func acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case slots <- struct{}{}:
		return nil
	default:
		return ErrBusy
	}
}

func available(ctx context.Context, tx *sql.Tx) error {
	var initialized bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users)
		OR EXISTS(SELECT 1 FROM initial_setup)`).Scan(&initialized)
	if err != nil {
		return err
	}
	if initialized {
		return ErrInitialized
	}
	return nil
}

func (s *Service) CanSetup(ctx context.Context, name string) error {
	if !username.MatchString(name) {
		return ErrInvalid
	}
	return s.store.Transaction(ctx, func(tx *sql.Tx) error {
		return available(ctx, tx)
	})
}

func (s *Service) Setup(ctx context.Context, name string, password []byte) error {
	return s.create(ctx, name, password, nil)
}

func (s *Service) create(ctx context.Context, name string, password []byte, finish func(*sql.Tx, string) error) error {
	if !username.MatchString(name) || len(password) > maxPassword || !utf8.Valid(password) ||
		utf8.RuneCount(bytes.TrimSpace(password)) < 12 || bytes.ContainsAny(password, "\x00\r\n") {
		return ErrInvalid
	}
	if err := acquire(ctx); err != nil {
		return err
	}
	defer func() { <-slots }()
	salt := make([]byte, 16)
	rand.Read(salt)
	hash := argon2.IDKey(password, salt, iterations, memory, parallelism, 32)
	defer clear(hash)
	return s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if err := available(ctx, tx); err != nil {
			return err
		}
		id := rand.Text()
		at := s.now().UTC().Format(time.RFC3339Nano)
		_, err := tx.ExecContext(ctx, `INSERT INTO users
			(id,username,role,password_algorithm,password_version,memory_kib,iterations,parallelism,salt,password_hash,created_at)
			VALUES (?,?,'administrator','argon2id',?,?,?,?,?,?,?)`,
			id, strings.ToLower(name), argon2.Version, memory, iterations, parallelism, salt, hash, at)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO initial_setup VALUES (1,?,?)", id, at)
		if err == nil && finish != nil {
			return finish(tx, id)
		}
		return err
	})
}

func (s *Service) VerifyPassword(ctx context.Context, name string, password []byte, ip netip.Addr) (string, error) {
	if !username.MatchString(name) || len(password) == 0 || len(password) > maxPassword ||
		!ip.IsValid() || ip.Zone() != "" {
		return "", ErrDenied
	}
	if err := acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-slots }()
	name = strings.ToLower(name)
	var id string
	var salt, expected []byte
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if err := reserve(ctx, tx, name, ip.Unmap().String(), s.now()); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `SELECT id,salt,password_hash FROM users WHERE username=?
			AND password_algorithm='argon2id' AND password_version=? AND memory_kib=?
			AND iterations=? AND parallelism=?`, name, argon2.Version, memory, iterations, parallelism).
			Scan(&id, &salt, &expected)
		if errors.Is(err, sql.ErrNoRows) {
			salt = make([]byte, 16)
			rand.Read(salt)
			expected = make([]byte, 32)
			return nil
		}
		return err
	})
	if err != nil {
		return "", err
	}
	defer clear(expected)
	actual := argon2.IDKey(password, salt, iterations, memory, parallelism, 32)
	defer clear(actual)
	if subtle.ConstantTimeCompare(actual, expected) != 1 || id == "" {
		err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,outcome,source)
				VALUES(?,coalesce((SELECT role FROM users WHERE id=?),'unknown'),'password.verify','account','denied',?)`,
				id, id, ip.Unmap().String())
			return err
		})
		if err != nil {
			return "", err
		}
		return "", ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return id, nil
}
