package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"time"

	"homelabs/internal/modules/database"
	"homelabs/internal/modules/jobs"
)

func (s *Service) DatabaseOperation(ctx context.Context, token, key string, r database.Request, run func(context.Context, database.Request) (database.Result, error)) (database.Result, error) {
	var empty database.Result
	target, err := s.DatabaseTarget(ctx, token, r.ID)
	if err != nil {
		return empty, err
	}
	r.Target = target
	if !r.Valid() {
		return empty, ErrForbidden
	}
	permission := Permission{Kind: "database", ID: r.ID, Action: "read"}
	if !r.Read() {
		if !keyPattern.MatchString(key) {
			return empty, ErrForbidden
		}
		permission.Action = "manage"
	} else if r.Action != "catalog" {
		permission.Kind = "database_object"
		permission.Object = r.Scope()
	}
	ref := rand.Text()
	var actor Identity
	audit := func(ctx context.Context, tx *sql.Tx, phase, outcome string) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,outcome,source,event_ref) VALUES(?,?,?,?,?,'loopback',?)`, actor.UserID, actor.Role, "database."+r.Action+"."+phase, r.ID+":"+r.Scope(), outcome, ref)
		return err
	}
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var e error
		actor, e = s.AuthorizeTx(ctx, tx, token, permission)
		if e != nil {
			return e
		}
		if !r.Read() {
			at := s.now().UTC().Format(time.RFC3339Nano)
			res, e := tx.ExecContext(ctx, `INSERT INTO jobs(id,actor,profile,kind,request_key,state,progress,created_at,updated_at)
 VALUES(?,?,'database','database.operation',?,'running',0,?,?) ON CONFLICT(actor,request_key) DO NOTHING`, ref, actor.UserID, "database:"+key, at, at)
			if e != nil {
				return e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return jobs.ErrConflict
			}
		}
		return audit(ctx, tx, "begin", "success")
	})
	if err != nil {
		return empty, err
	}
	result, runErr := run(ctx, r)
	finish, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = s.store.Transaction(finish, func(tx *sql.Tx) error {
		who, e := s.AuthorizeTx(finish, tx, token, permission)
		var current string
		if e != nil || who.UserID != actor.UserID || tx.QueryRowContext(finish, "SELECT target FROM db_connections WHERE id=?", r.ID).Scan(&current) != nil || current != target {
			runErr = ErrForbidden
		}
		outcome, state, progress := "success", "success", 100
		if runErr != nil {
			outcome, state, progress = "denied", "failed", 0
		}
		if !r.Read() {
			if _, e = tx.ExecContext(finish, "UPDATE jobs SET state=?,progress=?,updated_at=?,sequence=sequence+1 WHERE id=? AND state='running'", state, progress, s.now().UTC().Format(time.RFC3339Nano), ref); e != nil {
				return e
			}
			result.JobID = ref
		}
		return audit(finish, tx, "end", outcome)
	})
	if err != nil {
		return empty, err
	}
	if runErr != nil {
		return empty, runErr
	}
	return result, nil
}
