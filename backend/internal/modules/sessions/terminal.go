package sessions

import (
	"context"
	"database/sql"

	"homelabs/internal/modules/terminal"
)

func (s *Service) ConsoleAccess(ctx context.Context, token, name string, record bool) (Identity, error) {
	var who Identity
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		who, err = s.AuthorizeTx(ctx, tx, token, Permission{Kind: "terminal", ID: name, Action: "connect"})
		if err != nil {
			return err
		}
		if who.Role != "administrator" {
			return ErrForbidden
		}
		if _, err = s.AuthorizeTx(ctx, tx, token, Permission{Kind: "container", ID: name, Action: "read"}); err != nil {
			return err
		}
		if record {
			_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source) VALUES(?,?,'terminal.connect',?,'loopback')`, who.UserID, who.Role, name)
		}
		return err
	})
	return who, err
}

func (s *Service) terminalScope(ctx context.Context, token string) (map[string]bool, error) {
	allowed := map[string]bool{}
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		who, err := lookup(ctx, tx, token, s.now())
		if err != nil {
			return err
		}
		if who.Role != "administrator" {
			return ErrForbidden
		}
		var recent bool
		now := s.now().Unix()
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=? AND reauthenticated_at>? AND reauthenticated_at<=?)`, who.ID, now-300, now).Scan(&recent); err != nil {
			return err
		}
		if !recent {
			return ErrForbidden
		}
		rows, err := tx.QueryContext(ctx, `SELECT resource_id FROM resource_grants WHERE user_id=? AND object_id='' AND expires_at>?
			AND ((kind='terminal' AND action='connect') OR (kind='container' AND action='read'))
			GROUP BY resource_id HAVING count(*)=2`, who.UserID, now)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				return err
			}
			allowed[id] = true
		}
		return rows.Err()
	})
	return allowed, err
}

func (s *Service) TerminalTargets(ctx context.Context, token string, inventory func(context.Context) ([]terminal.Target, error)) ([]terminal.Target, error) {
	before, err := s.terminalScope(ctx, token)
	if err != nil {
		return nil, err
	}
	out := []terminal.Target{}
	if len(before) == 0 {
		return out, nil
	}
	items, err := inventory(ctx)
	if err != nil {
		return nil, err
	}
	after, err := s.terminalScope(ctx, token)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if before[item.Name] && after[item.Name] {
			out = append(out, item)
		}
	}
	return out, nil
}
