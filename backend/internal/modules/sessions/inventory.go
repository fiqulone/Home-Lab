package sessions

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"syscall"
	"time"

	"homelabs/internal/modules/home"
	"homelabs/internal/modules/storage"
)

var ErrVolume = errors.New("volume not eligible")

func (s *Service) ReadVolume(ctx context.Context, token, id string) (storage.Approved, error) {
	var a storage.Approved
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := s.AuthorizeTx(ctx, tx, token, Permission{Kind: "volume", ID: id, Action: "read"}); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, "SELECT uuid,mount_point,filesystem,capacity,managed_by FROM approved_volumes WHERE uuid=?", id).Scan(&a.UUID, &a.Path, &a.Filesystem, &a.Capacity, &a.Manager)
	})
	return a, err
}

func (s *Service) Online(ctx context.Context, token string) ([]home.Kit, error) {
	var result []home.Kit
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		who, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		result, err = home.Online(ctx, tx, who.UserID, now)
		return err
	})
	return result, err
}

func (s *Service) Volumes(ctx context.Context, token string, devices bool, read func() (storage.Inventory, error)) ([]storage.Device, error) {
	result := []storage.Device{}
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		now := s.now()
		who, err := lookup(ctx, tx, token, now)
		if err != nil {
			return err
		}
		if devices && who.Role != "administrator" {
			return ErrForbidden
		}
		inv, err := read()
		if err != nil {
			return err
		}
		if devices {
			rows, err := tx.QueryContext(ctx, `SELECT resource_id FROM resource_grants g WHERE user_id=? AND kind='volume'
				AND action='manage' AND expires_at>? AND NOT EXISTS(SELECT 1 FROM approved_volumes WHERE uuid=g.resource_id)`, who.UserID, now.Unix())
			if err != nil {
				return err
			}
			defer rows.Close()
			allowed := map[string]bool{}
			for rows.Next() {
				var uuid string
				if err := rows.Scan(&uuid); err != nil {
					return err
				}
				allowed[uuid] = true
			}
			for _, item := range inv.Items {
				item.Eligible = item.Eligible && allowed[item.UUID]
				result = append(result, item.Device)
			}
			return rows.Err()
		}
		rows, err := tx.QueryContext(ctx, `SELECT uuid,mount_point,filesystem,capacity,managed_by,max(g.action='manage'),max(g.action='read'),max(g.action='upload'),max(g.action='download')
			FROM approved_volumes v JOIN resource_grants g ON g.kind='volume' AND g.resource_id=v.uuid
			WHERE g.user_id=? AND g.expires_at>? AND g.object_id=''
			GROUP BY uuid HAVING max(g.action='read') OR (max(g.action='manage') AND ?='administrator') ORDER BY uuid LIMIT 512`, who.UserID, now.Unix(), who.Role)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a storage.Approved
			var manage, browse, upload, download bool
			if err := rows.Scan(&a.UUID, &a.Path, &a.Filesystem, &a.Capacity, &a.Manager, &manage, &browse, &upload, &download); err != nil {
				return err
			}
			d := inv.Reconcile(a)
			d.Eligible = manage && who.Role == "administrator"
			d.Browse = browse
			d.Download = browse && download
			d.Write = browse && upload && who.Role != "viewer" && a.Manager == "panel" && a.Filesystem == "ext4" && d.Status == "mounted"
			result = append(result, d)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Service) Register(ctx context.Context, token, uuid string, remove bool, read func() (storage.Inventory, error)) error {
	return s.register(ctx, token, uuid, remove, read, storage.RegistryDir)
}

func (s *Service) register(ctx context.Context, token, uuid string, remove bool, read func() (storage.Inventory, error), dir string) error {
	if len(uuid) > 64 || !storage.UUID.MatchString(uuid) {
		return ErrVolume
	}
	var lock *os.File
	defer func() {
		if lock != nil {
			lock.Close()
		}
	}()
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		who, err := s.AuthorizeTx(ctx, tx, token, Permission{Kind: "volume", ID: uuid, Action: "manage"})
		if err != nil {
			return err
		}
		action := "volume.register"
		var result sql.Result
		if remove {
			action = "volume.unregister"
			result, err = tx.ExecContext(ctx, "DELETE FROM approved_volumes WHERE uuid=?", uuid)
		} else {
			inv, e := read()
			if e != nil {
				return e
			}
			item, unique := inv.Find(uuid)
			if !unique || !item.Eligible || item.Status != "unregistered" {
				return ErrVolume
			}
			path, mode := "/mnt/homelabs/"+uuid, "panel"
			if item.Mounted {
				if !storage.SafePath(item.Path) || strings.HasPrefix(item.Path, "/mnt/homelabs/") {
					return ErrVolume
				}
				path, mode = item.Path, "external"
			}
			result, err = tx.ExecContext(ctx, `INSERT INTO approved_volumes(uuid,mount_point,managed_by,filesystem,capacity,created_at)
				SELECT ?,?,?,?,?,? WHERE (SELECT count(*) FROM approved_volumes)<512 ON CONFLICT DO NOTHING`, uuid, path, mode, item.Filesystem, item.Capacity, s.now().Unix())
		}
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrVolume
		}
		if remove {
			if _, err := tx.ExecContext(ctx, "DELETE FROM resource_grants WHERE kind='volume' AND resource_id=?", uuid); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor,role,action,resource,source) VALUES(?,?,?,?,'loopback')`, who.UserID, who.Role, action, uuid); err != nil {
			return err
		}
		lock, err = os.Open(dir)
		if err != nil {
			return err
		}
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return err
		}
		if remove {
			if err := os.Remove(dir + "/approved.json"); err != nil && !os.IsNotExist(err) {
				return err
			}
			return lock.Sync()
		}
		return nil
	})
	if err != nil {
		return err
	}
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return storage.Export(syncCtx, s.store, dir)
}
