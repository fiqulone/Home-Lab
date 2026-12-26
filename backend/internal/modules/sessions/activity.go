package sessions

import (
	"context"
	"database/sql"
)

type Event struct {
	Action  string `json:"action"`
	At      string `json:"at"`
	Outcome string `json:"outcome"`
}

type Activity struct {
	TOTP          bool    `json:"totp"`
	RecoveryCount int     `json:"recoveryCount"`
	Events        []Event `json:"events"`
}

func (s *Service) Activity(ctx context.Context, token string) (Activity, error) {
	result := Activity{Events: []Event{}}
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		who, err := lookup(ctx, tx, token, s.now())
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mfa_credentials WHERE user_id=?),
			(SELECT count(*) FROM recovery_codes WHERE user_id=?)`, who.UserID, who.UserID).Scan(&result.TOTP, &result.RecoveryCount); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT action,at,outcome FROM audit_events WHERE actor=? ORDER BY id DESC LIMIT 50`, who.UserID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var event Event
			if err := rows.Scan(&event.Action, &event.At, &event.Outcome); err != nil {
				return err
			}
			result.Events = append(result.Events, event)
		}
		return rows.Err()
	})
	return result, err
}
