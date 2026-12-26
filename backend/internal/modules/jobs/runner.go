package jobs

import (
	"context"
	"database/sql"
	"errors"

	"homelabs/internal/worker/protocol"
)

func (s *Service) Recover(ctx context.Context) error {
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET state='interrupted',
			sequence=sequence+1, updated_at=? WHERE state='running'`, now())
		return err
	})
	if err == nil {
		s.notify()
	}
	return err
}

func (s *Service) claim(ctx context.Context, cancel context.CancelFunc) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var job Job
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		job, err = scan(tx.QueryRowContext(ctx, `UPDATE jobs SET state='running',
			sequence=sequence+1, updated_at=? WHERE id=(
				SELECT id FROM jobs WHERE state='queued' ORDER BY created_at,id LIMIT 1
			) RETURNING id, profile, state, progress, sequence`, now()))
		return err
	})
	if err == nil {
		s.active, s.cancel = job.ID, cancel
	}
	return job, err
}

func (s *Service) update(ctx context.Context, id, state string, progress int) error {
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE jobs SET state=?, progress=max(progress,?), sequence=sequence+1,
			updated_at=? WHERE id=? AND state='running' AND (progress<=? OR ?='failed')`, state, progress, now(), id, progress, state)
		return err
	})
	if err == nil {
		s.notify()
	}
	return err
}

func (s *Service) Run(ctx context.Context, check func(context.Context, protocol.Profile) error) error {
	for ctx.Err() == nil {
		changed := s.watch()
		task, cancel := context.WithCancel(ctx)
		job, err := s.claim(ctx, cancel)
		if errors.Is(err, sql.ErrNoRows) {
			cancel()
			select {
			case <-ctx.Done():
				return nil
			case <-changed:
				continue
			}
		}
		if err != nil {
			cancel()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		s.notify()
		result := s.execute(task, job, func() error { return check(task, job.Profile) })
		cancel()
		s.mu.Lock()
		s.active, s.cancel = "", nil
		s.mu.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		state, progress := "success", 100
		if result != nil {
			state, progress = "failed", job.Progress
		}
		if err := s.update(ctx, job.ID, state, progress); err != nil && ctx.Err() == nil {
			return err
		}
	}
	return nil
}
