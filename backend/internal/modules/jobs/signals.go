package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type Status struct {
	State    string `json:"state"`
	Progress int    `json:"progress"`
}

type Event struct {
	ID        int64  `json:"id"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	JobID     string `json:"jobId"`
	Payload   Status `json:"payload"`
}

func (s *Service) Replay(ctx context.Context, actor, id string, cursor int64) ([]Event, error) {
	var events []Event
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		job, err := scan(tx.QueryRowContext(ctx, fields+"WHERE actor=? AND id=?", actor, id))
		if err != nil {
			return err
		}
		if cursor < 0 || cursor > job.Sequence {
			return ErrConflict
		}
		rows, err := tx.QueryContext(ctx, `SELECT sequence,recorded_at,state,progress FROM job_events
			WHERE job_id=? AND sequence>? ORDER BY sequence LIMIT 32`, id, cursor)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e := Event{JobID: id, Type: "job.status"}
			if err := rows.Scan(&e.ID, &e.Timestamp, &e.Payload.State, &e.Payload.Progress); err != nil {
				return err
			}
			events = append(events, e)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(events) > 0 && events[0].ID != cursor+1 {
			last := events[len(events)-1]
			last.Type = "reset"
			events = []Event{last}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

type Authorize func(context.Context, string, string) bool

func (s *Service) Stream(w http.ResponseWriter, r *http.Request, actor, id string, allowed Authorize) {
	ctx := r.Context()
	if allowed == nil || !allowed(ctx, actor, id) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var cursor int64
	if raw := r.Header.Get("Last-Event-ID"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		cursor = n
	}
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	controller := http.NewResponseController(w)
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	started := false
	send := func(frame string) bool {
		if ctx.Err() != nil || !allowed(ctx, actor, id) {
			return false
		}
		err := controller.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			started = true
		}
		_, err = fmt.Fprint(w, frame)
		return err == nil && controller.Flush() == nil
	}
	for {
		changed := s.watch()
		events, err := s.Replay(ctx, actor, id, cursor)
		if err != nil {
			if !started {
				switch {
				case errors.Is(err, sql.ErrNoRows):
					w.WriteHeader(http.StatusNotFound)
				case errors.Is(err, ErrConflict):
					w.WriteHeader(http.StatusBadRequest)
				default:
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			}
			return
		}
		for _, e := range events {
			data, err := json.Marshal(e)
			if err != nil || !send(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Type, data)) {
				return
			}
			cursor = e.ID
		}
		if !started && !send(": connected\n\n") {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-heartbeat.C:
			if !send(": heartbeat\n\n") {
				return
			}
		}
	}
}
