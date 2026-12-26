package sessions

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/backup"
)

func (s *Service) Repository(ctx context.Context, token, id string, register bool, read func(context.Context, string) (backup.Reference, error)) (backup.Repository, error) {
	var empty backup.Repository
	who, err := s.Current(ctx, token)
	if err != nil {
		return empty, err
	}
	if who.Role != "administrator" || register && id == "" {
		return empty, ErrForbidden
	}
	ref, err := read(ctx, "")
	if err != nil {
		return empty, err
	}
	if id != "" && id != ref.ID {
		return empty, sql.ErrNoRows
	}
	now := s.now()
	audit := func(ctx context.Context, tx *sql.Tx, action, outcome string) error {
		_, e := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source,outcome) VALUES(?,?,?,?,'loopback',?)`, who.UserID, who.Role, action, ref.ID, outcome)
		return e
	}
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var attempted int64
		var target string
		e := tx.QueryRowContext(ctx, `SELECT target,attempted,registered,checked,locked_until,verified_bytes FROM backup_repositories WHERE id=?`, ref.ID).Scan(&target, &attempted, &ref.Registered, &ref.Checked, &ref.Until, &ref.Bytes)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if target != ref.Target {
			ref.Registered = false
			ref.Checked, ref.Until, ref.Bytes = 0, 0, 0
		}
		if id == "" {
			return nil
		}
		var recent bool
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=? AND reauthenticated_at>? AND reauthenticated_at<=?)`, who.ID, now.Add(-5*time.Minute).Unix(), now.Unix()).Scan(&recent)
		if e != nil || !recent {
			return ErrForbidden
		}
		if !register && !ref.Registered {
			return sql.ErrNoRows
		}
		if attempted > now.Unix()-60 {
			return auth.ErrLimited
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO backup_repositories(id,target,attempted,registered) VALUES(?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET target=excluded.target,attempted=excluded.attempted,registered=excluded.registered,checked=0,locked_until=0,verified_bytes=0`, ref.ID, ref.Target, now.Unix(), ref.Registered)
		if e != nil {
			return e
		}
		return audit(ctx, tx, "archive.verify.begin", "success")
	})
	if err != nil {
		return empty, err
	}
	if id == "" {
		return ref.Repository, nil
	}
	result, checkErr := read(ctx, ref.Target)
	finish, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = s.store.Transaction(finish, func(tx *sql.Tx) error {
		current, e := lookup(finish, tx, token, s.now())
		if e != nil || current.Role != "administrator" || current.ID != who.ID {
			checkErr = ErrForbidden
		}
		if checkErr != nil || result.Target != ref.Target || result.ID != id || result.Days != ref.Days || result.Bytes < 65536 || result.Checked < now.Unix() || result.Checked > s.now().Unix() || result.Until-result.Checked < int64(ref.Days)*86400 {
			if checkErr == nil {
				checkErr = errors.New("repository verification failed")
			}
			return audit(finish, tx, "archive.verify.end", "denied")
		}
		res, e := tx.ExecContext(finish, `UPDATE backup_repositories SET registered=1,checked=?,locked_until=?,verified_bytes=?,minimum_days=?,source=? WHERE id=? AND target=? AND attempted=?`, result.Checked, result.Until, result.Bytes, ref.Days, ref.Source, id, ref.Target, now.Unix())
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrForbidden
		}
		if register {
			if e = audit(finish, tx, "archive.register", "success"); e != nil {
				return e
			}
		}
		return audit(finish, tx, "archive.verify.end", "success")
	})
	if err != nil {
		return empty, err
	}
	if checkErr != nil {
		return empty, checkErr
	}
	result.Registered = true
	return result.Repository, nil
}
