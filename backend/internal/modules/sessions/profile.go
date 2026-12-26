package sessions

import (
	"context"
	"database/sql"
	"errors"
	"homelabs/internal/modules/network"
	"homelabs/internal/modules/settings"
)

var ErrProfile = errors.New("invalid profile")
var ErrRevision = errors.New("outdated profile")

func (s *Service) Profile(ctx context.Context, token string, p *settings.Preferences, choice *settings.Selection, items []network.Interface) (settings.Preferences, string, error) {
	var out settings.Preferences
	var name string
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		who, err := lookup(ctx, tx, token, s.now())
		if err != nil {
			return err
		}
		if who.Role != "administrator" {
			return ErrForbidden
		}
		if err = tx.QueryRowContext(ctx, `SELECT alias,interface,revision,coalesce((SELECT value FROM settings WHERE key='locale'),'id-ID'),coalesce((SELECT value FROM settings WHERE key='timezone'),'UTC') FROM panel_profile WHERE id=1`).Scan(&out.Alias, &name, &out.Revision, &out.Locale, &out.Timezone); err != nil {
			return err
		}
		if p == nil && choice == nil {
			return nil
		}
		var fresh bool
		now := s.now().Unix()
		if err = tx.QueryRowContext(ctx, `SELECT coalesce(reauthenticated_at>? AND reauthenticated_at<=?,0) FROM sessions WHERE id=?`, now-300, now, who.ID).Scan(&fresh); err != nil {
			return err
		}
		if !fresh {
			return ErrForbidden
		}
		action, resource := "settings.update", "panel"
		if choice != nil {
			if p != nil || !network.Allowed(choice.Name, items) {
				return ErrProfile
			}
			if choice.Revision != out.Revision {
				return ErrRevision
			}
			name = choice.Name
			action, resource = "network.monitor", name
		} else {
			if !p.Valid() {
				return ErrProfile
			}
			if p.Revision != out.Revision {
				return ErrRevision
			}
			out = *p
			for k, v := range map[string]string{"locale": p.Locale, "timezone": p.Timezone} {
				if _, err = tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,version=settings.version+1`, k, v); err != nil {
					return err
				}
			}
		}
		out.Revision++
		if _, err = tx.ExecContext(ctx, `UPDATE panel_profile SET alias=?,interface=?,revision=? WHERE id=1`, out.Alias, name, out.Revision); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source) VALUES(?,?,?,?,'loopback')`, who.UserID, who.Role, action, resource)
		return err
	})
	return out, name, err
}
