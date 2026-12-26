package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/netip"
	"os"
	"sync"
	"time"

	"homelabs/internal/modules/auth"
	"homelabs/internal/platform/sqlite"
)

const (
	ChallengeTTL = 2 * time.Minute
	IdleTTL      = 30 * time.Minute
	AbsoluteTTL  = 12 * time.Hour
)

type Service struct {
	store   *sqlite.Store
	auth    *auth.Service
	factors *auth.Factors
	now     func() time.Time
	mu      sync.Mutex
	changed chan struct{}
}

func New(store *sqlite.Store, factors *auth.Factors) *Service {
	return &Service{store: store, auth: auth.New(store), factors: factors, now: time.Now, changed: make(chan struct{})}
}

type Identity struct {
	ID              string    `json:"id"`
	UserID          string    `json:"userId"`
	Username        string    `json:"username"`
	Role            string    `json:"role"`
	IdleAt          time.Time `json:"idleAt"`
	ExpiresAt       time.Time `json:"expiresAt"`
	AuthenticatedAt time.Time `json:"authenticatedAt"`
}

func issue() (string, []byte) {
	var raw [32]byte
	rand.Read(raw[:])
	defer clear(raw[:])
	digest := sha256.Sum256(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:]), digest[:]
}

func hash(token string) []byte {
	if len(token) != 43 {
		return nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return nil
	}
	defer clear(raw)
	digest := sha256.Sum256(raw)
	return digest[:]
}

func localLogin(ip netip.Addr) bool {
	if ip.IsLoopback() {
		return true
	}
	lan, err := netip.ParsePrefix(os.Getenv("HOMELABS_LOCAL_LOGIN_SUBNET"))
	return err == nil && lan == lan.Masked() && lan.Bits() >= 24 &&
		lan.Addr().Is4() && lan.Addr().IsPrivate() && lan.Contains(ip)
}

func (s *Service) Begin(ctx context.Context, name string, password []byte, ip netip.Addr, old string) (string, bool, error) {
	id, err := s.auth.VerifyPassword(ctx, name, password, ip)
	if err != nil {
		return "", false, err
	}
	token, digest := issue()
	required := true
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		if localLogin(ip) {
			var deferred bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM deferred_totp d JOIN users u ON u.id=d.user_id WHERE u.id=? AND u.mfa_enabled=0)`, id).Scan(&deferred); err != nil {
				return err
			}
			if deferred {
				required = false
				return createSession(ctx, tx, id, old, digest, now)
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM login_challenges WHERE expires_at<=?", now.Unix()); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO login_challenges(token_hash,user_id,address,expires_at)
			SELECT ?,id,?,? FROM users WHERE id=? AND mfa_enabled=1`, digest, ip.Unmap().String(), now.Add(ChallengeTTL).Unix(), id)
		return changed(result, err)
	})
	if err != nil {
		return "", false, err
	}
	if !required {
		s.notify()
	}
	return token, required, nil
}

func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return auth.ErrDenied
	}
	return nil
}

func (s *Service) Complete(ctx context.Context, challenge, code, old string, ip netip.Addr) (string, error) {
	token, digest := issue()
	var denied bool
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		var user string
		err := tx.QueryRowContext(ctx, `UPDATE login_challenges SET attempts=attempts+1
			WHERE token_hash=? AND address=? AND expires_at>? AND attempts<5 RETURNING user_id`,
			hash(challenge), ip.Unmap().String(), now.Unix()).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			return auth.ErrDenied
		}
		if err != nil {
			return err
		}
		err = s.factors.Consume(ctx, tx, user, code, now)
		if errors.Is(err, auth.ErrDenied) {
			denied = true
			_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,outcome,source)
				SELECT id,role,'mfa.verify','account','denied',? FROM users WHERE id=?`, ip.String(), user)
			return err
		}
		if err != nil {
			return err
		}
		return createSession(ctx, tx, user, old, digest, now)
	})
	if err != nil {
		return "", err
	}
	if denied {
		return "", auth.ErrDenied
	}
	s.notify()
	return token, nil
}

func createSession(ctx context.Context, tx *sql.Tx, user, old string, digest []byte, now time.Time) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM login_challenges WHERE user_id=?", user); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=? OR idle_at<=? OR expires_at<=?`,
		hash(old), now.Unix(), now.Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id IN (
			SELECT id FROM sessions WHERE user_id=? ORDER BY created_at DESC,id LIMIT -1 OFFSET 15
		)`, user); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO sessions
			(id,token_hash,user_id,created_at,idle_at,expires_at,authenticated_at) VALUES (?,?,?,?,?,?,?)`,
		rand.Text(), digest, user, now.Unix(), now.Add(IdleTTL).Unix(), now.Add(AbsoluteTTL).Unix(), now.Unix())
	return err
}

func lookup(ctx context.Context, tx *sql.Tx, token string, now time.Time) (Identity, error) {
	var who Identity
	var idle, expires, authenticated int64
	err := tx.QueryRowContext(ctx, `SELECT s.id,u.id,u.username,u.role,s.idle_at,s.expires_at,s.authenticated_at
		FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.idle_at>?
		AND s.expires_at>? AND (u.mfa_enabled=1 OR EXISTS(SELECT 1 FROM deferred_totp WHERE user_id=u.id))`, hash(token), now.Unix(), now.Unix()).
		Scan(&who.ID, &who.UserID, &who.Username, &who.Role, &idle, &expires, &authenticated)
	if errors.Is(err, sql.ErrNoRows) {
		return Identity{}, auth.ErrDenied
	}
	who.IdleAt = time.Unix(idle, 0).UTC()
	who.ExpiresAt = time.Unix(expires, 0).UTC()
	who.AuthenticatedAt = time.Unix(authenticated, 0).UTC()
	return who, err
}

func (s *Service) Current(ctx context.Context, token string) (Identity, error) {
	if token == "" {
		return Identity{}, auth.ErrDenied
	}
	var who Identity
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		who, err = lookup(ctx, tx, token, s.now())
		return err
	})
	return who, err
}

func (s *Service) Reauth(ctx context.Context, old string, password []byte, code string, ip netip.Addr) (string, error) {
	who, err := s.Current(ctx, old)
	if err != nil {
		return "", err
	}
	id, err := s.auth.VerifyPassword(ctx, who.Username, password, ip)
	if err != nil {
		return "", err
	}
	if id != who.UserID {
		return "", auth.ErrDenied
	}
	token, digest := issue()
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		current, err := lookup(ctx, tx, old, now)
		if err != nil {
			return err
		}
		if err := s.factors.Consume(ctx, tx, id, code, now); err != nil {
			return err
		}
		return changed(tx.ExecContext(ctx, `UPDATE sessions SET token_hash=?,authenticated_at=?,reauthenticated_at=?,
			idle_at=min(expires_at,?) WHERE id=?`, digest, now.Unix(), now.Unix(), now.Add(IdleTTL).Unix(), current.ID))
	})
	if err != nil {
		return "", err
	}
	s.notify()
	return token, nil
}
