package jobs

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"homelabs/internal/modules/applications"
)

func (s *Service) Deploy(ctx context.Context, op applications.Operation, key string, authorize func(*sql.Tx) (string, string, error)) (Job, error) {
	if !op.Valid() || len(key) != 36 || !validID.MatchString(key) {
		return Job{}, ErrConflict
	}
	raw, err := json.Marshal(op)
	if err != nil {
		return Job{}, err
	}
	j := Job{ID: rand.Text(), Profile: "docker", State: "queued", Sequence: 1}
	err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
		actor, session, err := authorize(tx)
		if err != nil {
			return err
		}
		previous, err := scan(tx.QueryRowContext(ctx, fields+`WHERE actor=? AND request_key=? AND kind='application.deploy'`, actor, "deploy/"+key))
		if err == nil {
			var original []byte
			if err = tx.QueryRowContext(ctx, "SELECT request FROM deployments WHERE job_id=?", previous.ID).Scan(&original); err != nil {
				return err
			}
			if !bytes.Equal(original, raw) {
				return ErrConflict
			}
			j = previous
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var active bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM jobs WHERE kind='application.deploy' AND state IN ('queued','running'))`).Scan(&active); err != nil {
			return err
		}
		if active {
			return ErrConflict
		}
		at := now()
		if _, err = tx.ExecContext(ctx, `INSERT INTO jobs(id,actor,profile,kind,request_key,state,progress,created_at,updated_at)
 VALUES(?,?,'docker','application.deploy',?,'queued',0,?,?)`, j.ID, actor, "deploy/"+key, at, at); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO deployments VALUES(?,?,?,?)", j.ID, session, op.Draft.Name, raw); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,event_ref,source) VALUES(?,'administrator',?,?,?,'loopback')`, actor, "application."+op.Action, op.Draft.Name, j.ID)
		return err
	})
	if err != nil {
		return Job{}, err
	}
	s.notify()
	return j, nil
}

func (s *Service) Latest(ctx context.Context, actor string) (*Job, error) {
	var j Job
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		j, err = scan(tx.QueryRowContext(ctx, fields+`WHERE actor=? AND kind='application.deploy' ORDER BY created_at DESC LIMIT 1`, actor))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &j, err
}

func (s *Service) execute(ctx context.Context, j Job, check func() error) error {
	if j.Profile != "docker" {
		return check()
	}
	var raw []byte
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		at := time.Now().Unix()
		return tx.QueryRowContext(ctx, `SELECT d.request FROM deployments d JOIN jobs j ON j.id=d.job_id
 JOIN sessions s ON s.id=d.session_id AND s.user_id=j.actor JOIN users u ON u.id=j.actor
 JOIN resource_grants g ON g.user_id=j.actor AND g.kind='application' AND g.resource_id=d.app AND g.action='manage'
 WHERE j.id=? AND u.role='administrator' AND s.idle_at>? AND s.expires_at>? AND s.reauthenticated_at>? AND g.expires_at>?`, j.ID, at, at, at-300, at).Scan(&raw)
	})
	if errors.Is(err, sql.ErrNoRows) {
		var readiness bool
		err = s.store.Transaction(ctx, func(tx *sql.Tx) error {
			return tx.QueryRowContext(ctx, `SELECT kind='worker.readiness' FROM jobs WHERE id=?`, j.ID).Scan(&readiness)
		})
		if err == nil && readiness {
			return check()
		}
		return ErrConflict
	}
	if err != nil {
		return err
	}
	var op applications.Operation
	if json.Unmarshal(raw, &op) != nil || !op.Valid() {
		return ErrConflict
	}
	_, err = applications.Exchange(ctx, op, func(n int) error { return s.update(ctx, j.ID, "running", n) })
	return err
}
