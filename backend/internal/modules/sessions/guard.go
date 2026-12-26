package sessions

import (
	"context"
	"database/sql"
	"homelabs/internal/modules/storage"
	"time"
)

type Hold struct {
	Volume string `json:"volume"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}
type GuardInput struct{ Volume, Action, Confirm string }

func guardAudit(ctx context.Context, tx *sql.Tx, who Identity, volume, reason string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source) VALUES(?,?,?,?,'loopback')`, who.UserID, who.Role, "guard."+reason, volume)
	return err
}

func (s *Service) Guard(ctx context.Context, token string, in *GuardInput) ([]Hold, error) {
	out := []Hold{}
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		who, err := lookup(ctx, tx, token, s.now())
		if err != nil {
			return err
		}
		if who.Role != "administrator" {
			return ErrForbidden
		}
		if in != nil {
			if !storage.UUID.MatchString(in.Volume) || in.Confirm != in.Volume {
				return ErrForbidden
			}
			if _, err = s.AuthorizeTx(ctx, tx, token, Permission{Kind: "volume", ID: in.Volume, Action: "manage"}); err != nil {
				return err
			}
			switch in.Action {
			case "suspend":
				err = changed(tx.ExecContext(ctx, `INSERT INTO volume_guard SELECT uuid,'manual',? FROM approved_volumes WHERE uuid=? ON CONFLICT DO NOTHING`, s.now().Unix(), in.Volume))
			case "release", "false-positive":
				err = changed(tx.ExecContext(ctx, "DELETE FROM volume_guard WHERE volume=?", in.Volume))
				if err == nil {
					_, err = tx.ExecContext(ctx, "DELETE FROM volume_activity WHERE volume=?", in.Volume)
				}
			default:
				return ErrForbidden
			}
			if err != nil {
				return err
			}
			if err = guardAudit(ctx, tx, who, in.Volume, in.Action); err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, "SELECT volume,reason,at FROM volume_guard ORDER BY at DESC")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h Hold
			if err = rows.Scan(&h.Volume, &h.Reason, &h.At); err != nil {
				return err
			}
			out = append(out, h)
		}
		return rows.Err()
	})
	return out, err
}

func checkBurst(ctx context.Context, tx *sql.Tx, j FileJob, now time.Time) (bool, error) {
	var held bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM volume_guard WHERE volume=?)", j.volume).Scan(&held); err != nil || held {
		return held, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM volume_activity WHERE at<=?", now.Unix()-60); err != nil {
		return false, err
	}
	destructive := j.op == "rename" || j.op == "trash" || j.op == "move"
	if _, err := tx.ExecContext(ctx, "INSERT INTO volume_activity VALUES(?,?,?,?)", j.volume, j.actor.ID, now.Unix(), destructive); err != nil {
		return false, err
	}
	var count, changes int
	if err := tx.QueryRowContext(ctx, `SELECT count(*),sum(destructive) FROM volume_activity WHERE volume=? AND session=?`, j.volume, j.actor.ID).Scan(&count, &changes); err != nil {
		return false, err
	}
	if count <= 60 && changes <= 12 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO volume_guard VALUES(?,'burst',?)`, j.volume, now.Unix()); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE id=?", j.actor.ID); err != nil {
		return false, err
	}
	return true, guardAudit(ctx, tx, j.actor, j.volume, "burst")
}
