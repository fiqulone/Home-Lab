package auth

import (
	"context"
	"database/sql"
	"time"
)

type Backoff struct {
	Seconds int64
}

func (Backoff) Error() string { return ErrLimited.Error() }
func (Backoff) Unwrap() error { return ErrLimited }

func reserve(ctx context.Context, tx *sql.Tx, account, address string, at time.Time) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM login_attempts WHERE attempted_at<=?", at.Add(-15*time.Minute).UnixMilli())
	if err != nil {
		return err
	}
	var total, byAccount, byIP, pair int
	var last int64
	err = tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER(WHERE account=?),
		count(*) FILTER(WHERE address=?), count(*) FILTER(WHERE account=? AND address=?),
		coalesce(max(attempted_at) FILTER(WHERE account=? AND address=?),0) FROM login_attempts`,
		account, address, account, address, account, address).Scan(&total, &byAccount, &byIP, &pair, &last)
	if err != nil {
		return err
	}
	if total >= 120 || byAccount >= 5 || byIP >= 5 {
		return ErrLimited
	}
	if pair > 0 {
		remaining := last + (1000 << (pair - 1)) - at.UnixMilli()
		if remaining > 0 {
			return Backoff{Seconds: (remaining + 999) / 1000}
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO login_attempts(account,address,attempted_at) VALUES (?,?,?)",
		account, address, at.UnixMilli())
	return err
}
