package sessions

import (
	"context"
	"database/sql"
	"errors"

	"homelabs/internal/modules/database"
)

func (s *Service) DatabaseTarget(ctx context.Context, token, name string) (string, error) {
	var target string
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := s.AuthorizeTx(ctx, tx, token, Permission{Kind: "database", ID: name, Action: "read"}); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, "SELECT target FROM db_connections WHERE id=?", name).Scan(&target)
	})
	return target, err
}

func (s *Service) Connections(ctx context.Context, token, name string, register bool, read func(context.Context, string) ([]database.Reference, error)) ([]database.Entry, error) {
	if name == "" {
		if register {
			return nil, ErrForbidden
		}
		if _, err := s.Current(ctx, token); err != nil {
			return nil, err
		}
	} else {
		if !database.ID.MatchString(name) {
			return nil, ErrForbidden
		}
		if _, err := s.Authorize(ctx, token, Permission{Kind: "database", ID: name, Action: "read"}); err != nil {
			return nil, err
		}
		if register {
			if _, err := s.Authorize(ctx, token, Permission{Kind: "database", ID: name, Action: "manage"}); err != nil {
				return nil, err
			}
		}
	}
	refs, err := read(ctx, name)
	if err != nil {
		return nil, err
	}
	if name != "" && (len(refs) != 1 || refs[0].ID != name || refs[0].Online == nil) {
		return nil, sql.ErrNoRows
	}
	entries := []database.Entry{}
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		for _, ref := range refs {
			who, e := s.AuthorizeTx(ctx, tx, token, Permission{Kind: "database", ID: ref.ID, Action: "read"})
			if name == "" && errors.Is(e, ErrForbidden) {
				continue
			}
			if e != nil {
				return e
			}
			if register {
				if _, e = s.AuthorizeTx(ctx, tx, token, Permission{Kind: "database", ID: name, Action: "manage"}); e != nil {
					return e
				}
				if !*ref.Online {
					return errors.New("database offline")
				}
				if _, e = tx.ExecContext(ctx, `INSERT INTO db_connections VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET engine=excluded.engine,target=excluded.target,registered_at=excluded.registered_at`, name, ref.Engine, ref.Target, s.now().Unix()); e != nil {
					return e
				}
				if _, e = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source) VALUES(?,?,'database.register',?,'loopback')`, who.UserID, who.Role, name); e != nil {
					return e
				}
			}
			if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM db_connections WHERE id=? AND engine=? AND target=?)`, ref.ID, ref.Engine, ref.Target).Scan(&ref.Registered); e != nil {
				return e
			}
			entries = append(entries, ref.Entry)
		}
		return nil
	})
	return entries, err
}
