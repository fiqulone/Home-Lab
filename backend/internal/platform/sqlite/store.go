package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"syscall"

	"homelabs/migrations"

	_ "modernc.org/sqlite"
)

type Store struct {
	db  *sql.DB
	dir string
}

func private(info os.FileInfo, mode os.FileMode) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && info.Mode() == mode
}

func Open(ctx context.Context, dir string) (*Store, error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, errors.New("invalid panel directory")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !private(info, os.ModeDir|0700) {
		return nil, errors.New("panel directory must be private and owned by service")
	}
	path := filepath.Join(dir, "panel.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		if err := file.Close(); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err = os.Lstat(path)
	if err != nil || !private(info, 0600) || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errors.New("unsafe panel database")
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(3000)&_pragma=foreign_keys(1)&_txlock=immediate"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, dir: dir}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Check(ctx context.Context) error {
	var version int
	return s.db.QueryRowContext(ctx, "SELECT max(version) FROM schema_migrations").Scan(&version)
}

func (s *Store) Transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrate(ctx context.Context) error {
	files, err := migrations.Files.ReadDir(".")
	if err != nil {
		return err
	}
	var tables, version, count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&tables); err != nil {
		return err
	}
	if tables > 0 {
		err := s.db.QueryRowContext(ctx, "SELECT count(*), max(version) FROM schema_migrations").Scan(&count, &version)
		if err != nil || version != count || version > len(files) {
			return errors.New("unknown or incompatible panel schema")
		}
		if version == len(files) {
			return nil
		}
		if _, err := s.Backup(ctx); err != nil {
			return fmt.Errorf("pre-migration backup: %w", err)
		}
	}
	return s.Transaction(ctx, func(tx *sql.Tx) error {
		for n := version + 1; n <= len(files); n++ {
			script, err := migrations.Files.ReadFile(fmt.Sprintf("%03d.sql", n))
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, string(script)); err != nil {
				return fmt.Errorf("migration %d: %w", n, err)
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(version) VALUES (?)", n); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Backup(ctx context.Context) (string, error) {
	file, err := os.CreateTemp(s.dir, ".snapshot-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", file.Name()); err != nil {
		return "", err
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	name := filepath.Join(s.dir, "panel-"+rand.Text()+".db")
	if err := os.Link(file.Name(), name); err != nil {
		return "", err
	}
	return name, nil
}
