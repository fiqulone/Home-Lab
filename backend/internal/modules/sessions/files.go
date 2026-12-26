package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"regexp"
	"time"

	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/storage"
)

var keyPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type FileJob struct {
	ID     string `json:"id"`
	actor  Identity
	volume string
	op     string
}

func (j FileJob) audit(ctx context.Context, tx *sql.Tx, phase, outcome string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,outcome,source,event_ref) VALUES(?,?,?,?,?,'loopback',?)`, j.actor.UserID, j.actor.Role, "file."+j.op+"."+phase, j.volume, outcome, j.ID)
	return err
}

func (s *Service) BeginFile(ctx context.Context, token, key string, req storage.Transfer) (FileJob, error) {
	j := FileJob{ID: rand.Text(), volume: req.Volume.UUID, op: req.Action}
	if !req.Valid() || !req.Read() && !keyPattern.MatchString(key) {
		return j, ErrForbidden
	}
	var held bool
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		actions := []string{"read"}
		if req.Read() || req.Action == "copy" {
			actions = append(actions, "download")
		}
		if !req.Read() {
			actions = append(actions, "upload")
		}
		if req.Action == "rename" || req.Action == "move" || req.Action == "trash" {
			actions = append(actions, "manage")
		}
		for _, action := range actions {
			who, err := s.AuthorizeTx(ctx, tx, token, Permission{Kind: "volume", ID: j.volume, Action: action})
			if err != nil {
				return err
			}
			j.actor = who
		}
		var a storage.Approved
		if err := tx.QueryRowContext(ctx, "SELECT uuid,mount_point,filesystem,capacity,managed_by FROM approved_volumes WHERE uuid=?", j.volume).Scan(&a.UUID, &a.Path, &a.Filesystem, &a.Capacity, &a.Manager); err != nil {
			return err
		}
		if a != req.Volume {
			return ErrForbidden
		}
		if !req.Read() {
			at := s.now().UTC().Format(time.RFC3339Nano)
			res, err := tx.ExecContext(ctx, `INSERT INTO jobs(id,actor,profile,kind,request_key,state,progress,created_at,updated_at)
 VALUES(?,?,'files','files.change',?,'running',0,?,?) ON CONFLICT(actor,request_key) DO NOTHING`, j.ID, j.actor.UserID, "file:"+key, at, at)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return jobs.ErrConflict
			}
			held, err = checkBurst(ctx, tx, j, s.now())
			if err != nil {
				return err
			}
			if held {
				if _, err = tx.ExecContext(ctx, "DELETE FROM jobs WHERE id=?", j.ID); err != nil {
					return err
				}
				return j.audit(ctx, tx, "blocked", "denied")
			}
		}
		return j.audit(ctx, tx, "begin", "success")
	})
	if err == nil && held {
		s.notify()
		return FileJob{}, ErrForbidden
	}
	return j, err
}

func (s *Service) EndFile(j FileJob, success bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	state, outcome, progress := "failed", "denied", 0
	if success {
		state, outcome, progress = "success", "success", 100
	}
	return s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if j.op != "preview" && j.op != "download" {
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state=?,progress=?,sequence=sequence+1,updated_at=? WHERE id=? AND state='running' AND kind='files.change'`, state, progress, s.now().UTC().Format(time.RFC3339Nano), j.ID); err != nil {
				return err
			}
		}
		return j.audit(ctx, tx, "end", outcome)
	})
}
