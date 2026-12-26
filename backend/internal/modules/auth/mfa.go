package auth

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

type Factors struct {
	key cipher.AEAD
}

func NewFactors(key cipher.AEAD) *Factors {
	return &Factors{key: key}
}

func NewSeed(name string) (string, error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Home Labs", AccountName: name, SecretSize: 20})
	if err != nil {
		return "", err
	}
	return key.Secret(), nil
}

func match(seed, code string, now time.Time) int64 {
	if len(code) != 6 {
		return -1
	}
	opts := totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}
	for _, delta := range []int{0, -1, 1} {
		at := now.Add(time.Duration(delta) * 30 * time.Second)
		if ok, err := totp.ValidateCustom(code, seed, at, opts); err == nil && ok {
			return at.Unix() / 30
		}
	}
	return -1
}

func aad(id string) []byte {
	return []byte("homelabs:totp:v1:" + id)
}

func (s *Service) Enroll(ctx context.Context, factors *Factors, id, seed, code, recovery string) ([]string, error) {
	step := match(seed, code, s.now())
	if step < 0 {
		return nil, ErrDenied
	}
	sealed := factors.key.Seal(nil, nil, []byte(seed), aad(id))
	codes := make([]string, 8)
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var enabled bool
		if err := tx.QueryRowContext(ctx, "SELECT mfa_enabled FROM users WHERE id=?", id).Scan(&enabled); err != nil {
			return err
		}
		if enabled {
			digest := sha256.Sum256([]byte(recovery))
			var valid bool
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM recovery_codes
				WHERE user_id=? AND code_hash=?)`, id, digest[:]).Scan(&valid)
			if err != nil {
				return err
			}
			if !valid {
				return ErrDenied
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM mfa_credentials WHERE user_id=?", id); err != nil {
				return err
			}
		} else if recovery != "" {
			return ErrDenied
		}
		return saveFactors(ctx, tx, id, sealed, step, codes)
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

func saveFactors(ctx context.Context, tx *sql.Tx, id string, sealed []byte, step int64, codes []string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO mfa_credentials(user_id,key_version,ciphertext,last_step)
			VALUES (?,1,?,?)`, id, sealed, step); err != nil {
		return err
	}
	for i := range codes {
		codes[i] = rand.Text()
		digest := sha256.Sum256([]byte(codes[i]))
		if _, err := tx.ExecContext(ctx, "INSERT INTO recovery_codes VALUES (?,?)", id, digest[:]); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE users SET mfa_enabled=1 WHERE id=?", id)
	return err
}

func (s *Service) SetupMFA(ctx context.Context, f *Factors, name string, password []byte, seed, code string) ([]string, error) {
	step := match(seed, code, s.now())
	if step < 0 {
		return nil, ErrDenied
	}
	codes := make([]string, 8)
	err := s.create(ctx, name, password, func(tx *sql.Tx, id string) error {
		sealed := f.key.Seal(nil, nil, []byte(seed), aad(id))
		return saveFactors(ctx, tx, id, sealed, step, codes)
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

func (s *Service) SetupDeferred(ctx context.Context, name string, password []byte) error {
	return s.create(ctx, name, password, func(tx *sql.Tx, id string) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO deferred_totp VALUES(?)", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source) VALUES(?,'administrator','mfa.defer','account','loopback')`, id)
		return err
	})
}

func (f *Factors) Pending(session, seed string) []byte {
	return f.key.Seal(nil, nil, []byte(seed), []byte("pending:"+session))
}

func (f *Factors) Activate(ctx context.Context, tx *sql.Tx, id, session string, sealed []byte, code string, now time.Time) ([]string, error) {
	seed, err := f.key.Open(nil, nil, sealed, []byte("pending:"+session))
	if err != nil {
		return nil, ErrDenied
	}
	defer clear(seed)
	step := match(string(seed), code, now)
	if step < 0 {
		return nil, ErrDenied
	}
	codes := make([]string, 8)
	err = saveFactors(ctx, tx, id, f.key.Seal(nil, nil, seed, aad(id)), step, codes)
	return codes, err
}

func (f *Factors) Consume(ctx context.Context, tx *sql.Tx, id, code string, at time.Time) error {
	var sealed []byte
	var last int64
	err := tx.QueryRowContext(ctx, `SELECT ciphertext,last_step FROM mfa_credentials
		WHERE user_id=? AND key_version=1`, id).Scan(&sealed, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrDenied
	}
	if err != nil {
		return err
	}
	seed, err := f.key.Open(nil, nil, sealed, aad(id))
	if err != nil {
		return ErrDenied
	}
	defer clear(seed)
	step := match(string(seed), code, at)
	if step < 0 || step <= last {
		return ErrDenied
	}
	_, err = tx.ExecContext(ctx, "UPDATE mfa_credentials SET last_step=? WHERE user_id=?", step, id)
	return err
}
