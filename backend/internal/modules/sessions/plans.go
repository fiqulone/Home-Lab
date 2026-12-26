package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"homelabs/internal/modules/backup"
	"homelabs/internal/modules/jobs"
)

type ArchiveInput struct {
	Repository, Snapshot, Phase, Ticket, Confirm string
	Local                                        bool
}

func ticketKey(value string, local bool) string {
	if local {
		return "local:" + value
	}
	return "remote:" + value
}

type ArchiveJob struct {
	ID         string          `json:"id"`
	Repository string          `json:"repository"`
	Source     string          `json:"source"`
	Operation  string          `json:"operation"`
	Snapshot   string          `json:"snapshot"`
	Started    int64           `json:"started"`
	State      string          `json:"state"`
	Evidence   backup.Evidence `json:"evidence"`
	Ticket     string          `json:"ticket,omitempty"`
}
type Schedule struct {
	backup.Plan
	LastStage int64 `json:"lastStage"`
	DrillDue  bool  `json:"drillDue"`
	Due       int64 `json:"nextAt"`
	Last      int64 `json:"lastBackup"`
	Overdue   bool  `json:"overdue"`
}
type ArchiveWorker func(context.Context, backup.Task) (backup.Evidence, error)

func permitted(ctx context.Context, tx *sql.Tx, user, repo, capability string, now int64) error {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM archive_permissions p JOIN users u ON u.id=p.user_id WHERE u.role='administrator' AND p.user_id=? AND p.repository=? AND p.capability=? AND p.expires>?)`, user, repo, capability, now).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

func (s *Service) archiveActor(ctx context.Context, tx *sql.Tx, token string, after int64) (Identity, error) {
	now := s.now()
	who, err := lookup(ctx, tx, token, now)
	if err != nil {
		return who, err
	}
	if who.Role != "administrator" {
		return who, ErrForbidden
	}
	var at int64
	if tx.QueryRowContext(ctx, "SELECT coalesce(reauthenticated_at,0) FROM sessions WHERE id=?", who.ID).Scan(&at) != nil || at <= max(after, now.Unix()-300) || at > now.Unix() {
		return who, ErrForbidden
	}
	return who, nil
}

func archiveAudit(ctx context.Context, tx *sql.Tx, actor, repo, action, ref, outcome string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source,event_ref,outcome) VALUES(?,'administrator',?,?,'loopback',?,?)`, actor, "archive."+action, repo, ref, outcome)
	return err
}

func (s *Service) SavePlan(ctx context.Context, token, id string, p backup.Plan) error {
	now := s.now()
	due, ok := p.Next(now)
	if !ok || id != "" && id != p.Repository {
		return ErrForbidden
	}
	return s.store.Transaction(ctx, func(tx *sql.Tx) error {
		who, err := s.archiveActor(ctx, tx, token, 0)
		if err != nil {
			return err
		}
		if err = permitted(ctx, tx, who.UserID, p.Repository, "backup", now.Unix()); err != nil {
			return err
		}
		var target string
		if err = tx.QueryRowContext(ctx, `SELECT target FROM backup_repositories WHERE id=? AND registered=1 AND checked>0 AND minimum_days<=? AND source=?`, p.Repository, p.Days, p.Source).Scan(&target); err != nil {
			return err
		}
		raw, _ := json.Marshal(p)
		if id == "" {
			_, err = tx.ExecContext(ctx, `INSERT INTO archive_plans VALUES(?,?,?,?,?)`, p.Repository, target, who.UserID, string(raw), due)
		} else {
			err = changed(tx.ExecContext(ctx, `UPDATE archive_plans SET target=?,actor=?,config=?,due=? WHERE repository=?`, target, who.UserID, string(raw), due, id))
		}
		if err != nil {
			return err
		}
		return archiveAudit(ctx, tx, who.UserID, p.Repository, "plan", rand.Text(), "success")
	})
}

func (s *Service) ArchiveList(ctx context.Context, token, id string, plans bool) (any, error) {
	var data any
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		who, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		if who.Role != "administrator" {
			return ErrForbidden
		}
		if plans {
			rows, e := tx.QueryContext(ctx, `SELECT config,due,coalesce((SELECT max(started) FROM archive_runs r WHERE r.repository=p.repository AND r.source=json_extract(p.config,'$.source') AND r.target=p.target AND operation='backup' AND state='success'),0),
 coalesce((SELECT max(started) FROM archive_runs r WHERE r.repository=p.repository AND r.source=json_extract(p.config,'$.source') AND r.target=p.target AND operation='stage' AND state='success'),0)
 FROM archive_plans p WHERE repository IN (SELECT repository FROM archive_permissions WHERE user_id=? AND expires>? AND capability='backup')`, who.UserID, now.Unix())
			if e != nil {
				return e
			}
			defer rows.Close()
			list := []Schedule{}
			for rows.Next() {
				var raw string
				var plan Schedule
				if e = rows.Scan(&raw, &plan.Due, &plan.Last, &plan.LastStage); e != nil {
					return e
				}
				if e = json.Unmarshal([]byte(raw), &plan.Plan); e != nil {
					return e
				}
				plan.Overdue = !plan.Paused && now.Unix()-plan.Last > int64(plan.RPO)*3600
				plan.DrillDue = plan.LastStage == 0 || now.Unix()-plan.LastStage >= 30*86400
				list = append(list, plan)
			}
			data = list
			return rows.Err()
		}
		rows, e := tx.QueryContext(ctx, `SELECT id,repository,source,operation,snapshot,started,state,evidence FROM archive_runs WHERE (?='' OR id=?) AND repository IN (SELECT repository FROM archive_permissions WHERE user_id=? AND expires>?) ORDER BY started DESC,rowid DESC LIMIT 100`, id, id, who.UserID, now.Unix())
		if e != nil {
			return e
		}
		defer rows.Close()
		list := []ArchiveJob{}
		for rows.Next() {
			var raw string
			var j ArchiveJob
			if e = rows.Scan(&j.ID, &j.Repository, &j.Source, &j.Operation, &j.Snapshot, &j.Started, &j.State, &raw); e != nil {
				return e
			}
			if e = json.Unmarshal([]byte(raw), &j.Evidence); e != nil {
				return e
			}
			list = append(list, j)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		if id != "" {
			if len(list) == 0 {
				return sql.ErrNoRows
			}
			data = list[0]
		} else {
			data = list
		}
		return nil
	})
	return data, err
}

func (s *Service) RunArchive(ctx context.Context, token, key string, in ArchiveInput, worker ArchiveWorker) (ArchiveJob, error) {
	if !keyPattern.MatchString(key) {
		return ArchiveJob{}, ErrForbidden
	}
	return s.runArchive(ctx, token, "manual:"+key, in, false, worker)
}

func (s *Service) runArchive(ctx context.Context, token, key string, in ArchiveInput, scheduled bool, worker ArchiveWorker) (ArchiveJob, error) {
	now := s.now()
	t := backup.Task{ID: strings.ToLower(rand.Text()), Operation: "backup", Repository: in.Repository}
	var actor, session string
	var rejected bool
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if !scheduled {
			who, e := s.archiveActor(ctx, tx, token, 0)
			if e != nil {
				return e
			}
			actor = who.UserID
			session = who.ID
		}
		if in.Phase == "" {
			if in != (ArchiveInput{Repository: in.Repository}) {
				return ErrForbidden
			}
			var config, owner string
			var due int64
			query := `SELECT repository,target,actor,config,due FROM archive_plans WHERE repository=?`
			args := []any{in.Repository}
			if scheduled {
				query = `SELECT repository,target,actor,config,due FROM archive_plans WHERE due>0 AND due<=? ORDER BY due LIMIT 1`
				args = []any{now.Unix()}
			}
			if e := tx.QueryRowContext(ctx, query, args...).Scan(&t.Repository, &t.Target, &owner, &config, &due); e != nil {
				return e
			}
			var plan backup.Plan
			if json.Unmarshal([]byte(config), &plan) != nil {
				return ErrForbidden
			}
			t.Source, t.Days, t.Snapshot = plan.Source, plan.Days, t.ID
			if scheduled {
				actor = owner
				key = "schedule:" + t.Repository + ":" + time.Unix(due, 0).UTC().Format(time.RFC3339)
				next, ok := plan.Next(now)
				if !ok {
					return ErrForbidden
				}
				if _, e := tx.ExecContext(ctx, "UPDATE archive_plans SET due=? WHERE repository=?", next, t.Repository); e != nil {
					return e
				}
			}
			var valid bool
			if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM backup_repositories WHERE id=? AND target=? AND registered=1)", t.Repository, t.Target).Scan(&valid); e != nil {
				return e
			}
			if !valid || permitted(ctx, tx, actor, t.Repository, "backup", now.Unix()) != nil {
				if !scheduled {
					return ErrForbidden
				}
				rejected = true
			}
		} else {
			if in.Repository != "" || !backup.RunID.MatchString(in.Snapshot) || in.Phase != "stage" && in.Phase != "review" {
				return ErrForbidden
			}
			t.Operation, t.Snapshot, t.Days = in.Phase, in.Snapshot, 1
			t.Local = in.Local
			var raw string
			if e := tx.QueryRowContext(ctx, `SELECT repository,target,source,evidence FROM archive_runs WHERE id=? AND operation='backup' AND state='success'`, in.Snapshot).Scan(&t.Repository, &t.Target, &t.Source, &raw); e != nil {
				return e
			}
			if json.Unmarshal([]byte(raw), &t.Evidence) != nil || permitted(ctx, tx, actor, t.Repository, "restore", now.Unix()) != nil {
				return ErrForbidden
			}
			if in.Phase == "stage" {
				if in.Confirm != in.Snapshot || in.Ticket == "" {
					return ErrForbidden
				}
				var issued int64
				if e := tx.QueryRowContext(ctx, `DELETE FROM archive_reviews WHERE ticket=? AND actor=? AND session_id=? AND snapshot=? AND issued>? RETURNING issued`, ticketKey(in.Ticket, in.Local), actor, session, in.Snapshot, now.Unix()-300).Scan(&issued); e != nil {
					return ErrForbidden
				}
				if _, e := s.archiveActor(ctx, tx, token, issued); e != nil {
					return e
				}
			} else if in.Ticket != "" || in.Confirm != "" {
				return ErrForbidden
			}
		}
		if !t.Valid() {
			return ErrForbidden
		}
		res, e := tx.ExecContext(ctx, `INSERT INTO archive_runs(id,repository,target,source,actor,request_key,operation,snapshot,started,state) VALUES(?,?,?,?,?,?,?,?,?,'running') ON CONFLICT DO NOTHING`, t.ID, t.Repository, t.Target, t.Source, actor, key, t.Operation, t.Snapshot, now.Unix())
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return jobs.ErrConflict
		}
		return archiveAudit(ctx, tx, actor, t.Repository, t.Operation+".begin", t.ID, "success")
	})
	if err != nil {
		return ArchiveJob{}, err
	}
	job := ArchiveJob{ID: t.ID, Repository: t.Repository, Source: t.Source, Operation: t.Operation, Snapshot: t.Snapshot, Started: now.Unix(), State: "failed"}
	var evidence backup.Evidence
	if !rejected {
		evidence, err = worker(ctx, t)
		if err == nil && len(evidence.Digest) == 64 && evidence.Version != "" && evidence.Size > 0 && (t.Operation == "backup" && evidence.Until >= now.Unix()+int64(t.Days)*86400 || t.Operation != "backup" && evidence == t.Evidence) {
			job.State, job.Evidence = "success", evidence
		}
	}
	finish, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = s.store.Transaction(finish, func(tx *sql.Tx) error {
		outcome := "denied"
		if job.State == "success" {
			outcome = "success"
			if t.Operation == "review" {
				who, e := s.archiveActor(finish, tx, token, 0)
				if e != nil || who.UserID != actor || who.ID != session || permitted(finish, tx, actor, t.Repository, "restore", s.now().Unix()) != nil {
					job.State, outcome = "failed", "denied"
				} else {
					job.Ticket = rand.Text()
					if _, e = tx.ExecContext(finish, "DELETE FROM archive_reviews WHERE issued<=? OR (actor=? AND snapshot=?)", s.now().Unix()-300, actor, t.Snapshot); e != nil {
						return e
					}
					if _, e = tx.ExecContext(finish, "INSERT INTO archive_reviews VALUES(?,?,?,?,?)", ticketKey(job.Ticket, t.Local), actor, session, t.Snapshot, s.now().Unix()); e != nil {
						return e
					}
				}
			}
		}
		raw, _ := json.Marshal(job.Evidence)
		if e := changed(tx.ExecContext(finish, "UPDATE archive_runs SET state=?,evidence=? WHERE id=? AND state='running'", job.State, string(raw), job.ID)); e != nil {
			return e
		}
		return archiveAudit(finish, tx, actor, t.Repository, t.Operation+"."+job.State, t.ID, outcome)
	})
	if err != nil {
		return ArchiveJob{}, err
	}
	return job, nil
}

func (s *Service) RecoverArchives(ctx context.Context) (bool, error) {
	var interrupted bool
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if _, e := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source,event_ref,outcome) SELECT actor,'administrator','archive.interrupted',repository,'loopback',id,'denied' FROM archive_runs WHERE state='running'`); e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, "UPDATE archive_runs SET state='interrupted' WHERE state='running'")
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n > 0 {
			interrupted = true
		}
		return nil
	})
	return interrupted, err
}

func (s *Service) ScheduleArchives(ctx context.Context, worker ArchiveWorker, alert func()) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		job, err := s.runArchive(ctx, "", "", ArchiveInput{}, true, worker)
		if err == nil && job.State != "success" || err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, jobs.ErrConflict) && ctx.Err() == nil {
			alert()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
