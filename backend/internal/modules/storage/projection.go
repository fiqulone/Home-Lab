package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"homelabs/internal/platform/sqlite"
)

const RegistryDir = "/var/lib/homelabs-volumes"

var exportMu sync.Mutex

func Export(ctx context.Context, store *sqlite.Store, dir string) error {
	exportMu.Lock()
	defer exportMu.Unlock()
	items := []Approved{}
	err := store.Transaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT uuid,mount_point,filesystem,capacity,managed_by FROM approved_volumes ORDER BY uuid LIMIT 513")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a Approved
			if err := rows.Scan(&a.UUID, &a.Path, &a.Filesystem, &a.Capacity, &a.Manager); err != nil {
				return err
			}
			items = append(items, a)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	if len(items) > 512 {
		return ErrUnavailable
	}
	f, err := os.CreateTemp(dir, ".approved-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := json.NewEncoder(f).Encode(items); err != nil {
		return err
	}
	if err := f.Chmod(0640); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "approved.json"))
}
