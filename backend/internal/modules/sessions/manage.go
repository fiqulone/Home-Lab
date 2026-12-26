package sessions

import (
	"context"
	"database/sql"
	"time"
)

type Entry struct {
	ID        string    `json:"id"`
	Current   bool      `json:"current"`
	CreatedAt time.Time `json:"createdAt"`
	IdleAt    time.Time `json:"idleAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Service) List(ctx context.Context, token string) ([]Entry, error) {
	var entries []Entry
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		who, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id,created_at,idle_at,expires_at FROM sessions
			WHERE user_id=? AND idle_at>? AND expires_at>? ORDER BY created_at DESC LIMIT 128`,
			who.UserID, now.Unix(), now.Unix())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var entry Entry
			var created, idle, expires int64
			if err := rows.Scan(&entry.ID, &created, &idle, &expires); err != nil {
				return err
			}
			entry.Current = entry.ID == who.ID
			entry.CreatedAt = time.Unix(created, 0).UTC()
			entry.IdleAt = time.Unix(idle, 0).UTC()
			entry.ExpiresAt = time.Unix(expires, 0).UTC()
			entries = append(entries, entry)
		}
		return rows.Err()
	})
	return entries, err
}

func (s *Service) Revoke(ctx context.Context, token, id string, others bool) error {
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		who, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		if others {
			_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=? AND id<>?", who.UserID, who.ID)
		} else {
			if id == "" {
				id = who.ID
			}
			err = changed(tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=? AND id=?", who.UserID, id))
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM login_challenges WHERE user_id=?", who.UserID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE sessions SET idle_at=min(expires_at,?) WHERE id=?", now.Add(IdleTTL).Unix(), who.ID)
		return err
	})
	if err == nil {
		s.notify()
	}
	return err
}

func (s *Service) notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Service) Watch(ctx context.Context, token string, p Permission) (context.Context, context.CancelFunc) {
	stream, cancel := context.WithCancel(ctx)
	go func() {
		defer cancel()
		for stream.Err() == nil {
			s.mu.Lock()
			changed := s.changed
			s.mu.Unlock()
			who, err := s.Authorize(stream, token, p)
			if err != nil {
				return
			}
			wait := min(10*time.Second, who.IdleAt.Sub(s.now()), who.ExpiresAt.Sub(s.now()))
			if p.Kind == "terminal" || p.Kind == "container" {
				wait = min(wait, time.Second)
			}
			timer := time.NewTimer(wait)
			select {
			case <-stream.Done():
			case <-changed:
			case <-timer.C:
			}
			timer.Stop()
		}
	}()
	return stream, cancel
}
