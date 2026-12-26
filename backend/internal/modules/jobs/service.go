package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"regexp"
	"sync"
	"time"

	"homelabs/internal/platform/sqlite"
	"homelabs/internal/worker/protocol"
)

var (
	ErrConflict = errors.New("job request conflict")
	ErrFull     = errors.New("job capacity reached")
	validID     = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
)

type Job struct {
	ID       string           `json:"id"`
	Profile  protocol.Profile `json:"profile"`
	State    string           `json:"state"`
	Progress int              `json:"progress"`
	Sequence int64            `json:"sequence"`
}

type Service struct {
	store   *sqlite.Store
	mu      sync.Mutex
	changed chan struct{}
	streams chan struct{}
	active  string
	cancel  context.CancelFunc
}

func New(store *sqlite.Store) *Service {
	return &Service{store: store, changed: make(chan struct{}), streams: make(chan struct{}, 32)}
}

func (s *Service) watch() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

func (s *Service) notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.changed)
	s.changed = make(chan struct{})
}

func now() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
}

const fields = `SELECT id, profile, state, progress, sequence FROM jobs `

func scan(row *sql.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.Profile, &j.State, &j.Progress, &j.Sequence)
	return j, err
}

func (s *Service) Get(ctx context.Context, actor, id string) (Job, error) {
	var j Job
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		j, err = scan(tx.QueryRowContext(ctx, fields+"WHERE actor=? AND id=?", actor, id))
		return err
	})
	return j, err
}

func (s *Service) List(ctx context.Context, actor string) ([]Job, error) {
	items := make([]Job, 0)
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, fields+"WHERE actor=? ORDER BY created_at DESC,id DESC LIMIT 100", actor)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var j Job
			if err := rows.Scan(&j.ID, &j.Profile, &j.State, &j.Progress, &j.Sequence); err != nil {
				return err
			}
			items = append(items, j)
		}
		return rows.Err()
	})
	return items, err
}

func (s *Service) Enqueue(ctx context.Context, actor, key string, profile protocol.Profile) (Job, error) {
	if !profile.Valid() || !validID.MatchString(key) {
		return Job{}, ErrConflict
	}
	return s.create(ctx, actor, key, profile, "")
}

func (s *Service) Retry(ctx context.Context, actor, id string) (Job, error) {
	if !validID.MatchString(id) {
		return Job{}, ErrConflict
	}
	return s.create(ctx, actor, "retry/"+id, "", id)
}

func (s *Service) create(ctx context.Context, actor, key string, profile protocol.Profile, parent string) (Job, error) {
	if !validID.MatchString(actor) {
		return Job{}, ErrConflict
	}
	var job Job
	created := false
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if parent != "" {
			old, err := scan(tx.QueryRowContext(ctx, fields+"WHERE actor=? AND id=? AND kind='worker.readiness'", actor, parent))
			if err != nil {
				return err
			}
			if old.State != "failed" && old.State != "interrupted" {
				return ErrConflict
			}
			profile = old.Profile
		}
		existing, err := scan(tx.QueryRowContext(ctx, fields+"WHERE actor=? AND request_key=?", actor, key))
		if err == nil {
			if existing.Profile != profile {
				return ErrConflict
			}
			job = existing
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var total, owned int
		err = tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE actor=?)
			FROM jobs WHERE state IN ('queued','running')`, actor).Scan(&total, &owned)
		if err != nil {
			return err
		}
		if total >= 128 || owned >= 16 {
			return ErrFull
		}
		job = Job{ID: rand.Text(), Profile: profile, State: "queued", Sequence: 1}
		at := now()
		_, err = tx.ExecContext(ctx, `INSERT INTO jobs
			(id,actor,profile,request_key,retry_of,state,progress,created_at,updated_at)
			VALUES (?,?,?,?,nullif(?,''),'queued',0,?,?)`, job.ID, actor, profile, key, parent, at, at)
		created = true
		return err
	})
	if err != nil {
		return Job{}, err
	}
	if created {
		s.notify()
	}
	return job, nil
}

func (s *Service) Cancel(ctx context.Context, actor, id string) error {
	return s.CancelAuthorized(ctx, id, func(*sql.Tx) (string, error) { return actor, nil })
}

func (s *Service) CancelAuthorized(ctx context.Context, id string, authorize func(*sql.Tx) (string, error)) error {
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		actor, err := authorize(tx)
		if err != nil {
			return err
		}
		job, err := scan(tx.QueryRowContext(ctx, fields+"WHERE actor=? AND id=?", actor, id))
		if err != nil || job.State == "cancelled" {
			return err
		}
		if job.State != "queued" && job.State != "running" {
			return ErrConflict
		}
		res, err := tx.ExecContext(ctx, `UPDATE jobs SET state='cancelled', sequence=sequence+1,
			updated_at=? WHERE id=? AND kind='worker.readiness'`, now(), id)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				return ErrConflict
			}
		}
		return err
	})
	if err == nil {
		s.mu.Lock()
		if s.active == id && s.cancel != nil {
			s.cancel()
		}
		s.mu.Unlock()
		s.notify()
	}
	return err
}
