package sessions

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"time"

	"homelabs/internal/modules/auth"
)

func (s *Service) StartTOTP(ctx context.Context, token string, password []byte, ip netip.Addr) (string, error) {
	who, err := s.Current(ctx, token)
	if err != nil {
		return "", err
	}
	id, err := s.auth.VerifyPassword(ctx, who.Username, password, ip)
	if errors.Is(err, auth.ErrDenied) {
		return "", ErrForbidden
	}
	if err != nil {
		return "", err
	}
	if id != who.UserID {
		return "", auth.ErrDenied
	}
	seed, err := auth.NewSeed(who.Username)
	if err != nil {
		return "", err
	}
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		current, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		if current.ID != who.ID {
			return auth.ErrDenied
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM pending_totp WHERE expires_at<=? OR session_id=?", now.Unix(), who.ID); err != nil {
			return err
		}
		return changed(tx.ExecContext(ctx, `INSERT INTO pending_totp(session_id,ciphertext,expires_at)
 SELECT ?,?,? FROM deferred_totp WHERE user_id=?`, who.ID, s.factors.Pending(who.ID, seed), now.Add(5*time.Minute).Unix(), id))
	})
	if err != nil {
		return "", err
	}
	return seed, nil
}

func (s *Service) ConfirmTOTP(ctx context.Context, token, code string) (string, []string, error) {
	next, digest := issue()
	var codes []string
	denied := false
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		who, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		var sealed []byte
		err = tx.QueryRowContext(ctx, `UPDATE pending_totp SET attempts=attempts+1 WHERE session_id=? AND expires_at>? AND attempts<5
 AND EXISTS(SELECT 1 FROM deferred_totp WHERE user_id=?) RETURNING ciphertext`, who.ID, now.Unix(), who.UserID).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		codes, err = s.factors.Activate(ctx, tx, who.UserID, who.ID, sealed, code, now)
		if errors.Is(err, auth.ErrDenied) {
			denied = true
			_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,outcome,source) VALUES(?,?,'mfa.enroll','account','denied','loopback')`, who.UserID, who.Role)
			return err
		}
		if err != nil {
			return err
		}
		return createSession(ctx, tx, who.UserID, token, digest, now)
	})
	if err != nil {
		return "", nil, err
	}
	if denied {
		return "", nil, ErrForbidden
	}
	s.notify()
	return next, codes, nil
}
