package auth

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"errors"

	"homelabs/internal/platform/sqlite"
)

func (f *Factors) CheckKeys(ctx context.Context, store *sqlite.Store, next cipher.AEAD) error {
	return store.Transaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT user_id,ciphertext FROM mfa_credentials")
		if err != nil {
			return err
		}
		defer rows.Close()
		updates := make(map[string][]byte)
		for rows.Next() {
			var id string
			var sealed []byte
			if err := rows.Scan(&id, &sealed); err != nil {
				return err
			}
			plain, err := f.key.Open(nil, nil, sealed, aad(id))
			if err != nil {
				return err
			}
			if next != nil {
				if duplicate, err := next.Open(nil, nil, sealed, aad(id)); err == nil {
					clear(duplicate)
					clear(plain)
					return errors.New("replacement key unchanged")
				}
				updates[id] = next.Seal(nil, nil, plain, aad(id))
			}
			clear(plain)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if next == nil {
			return nil
		}
		if len(updates) == 0 {
			return errors.New("no enrolled accounts")
		}
		for id, sealed := range updates {
			if _, err := tx.ExecContext(ctx, "UPDATE mfa_credentials SET ciphertext=? WHERE user_id=?", sealed, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM login_challenges; DELETE FROM sessions;
			INSERT INTO audit_events(actor,role,action,resource) VALUES('system','service','key.rotate','totp')`)
		return err
	})
}
