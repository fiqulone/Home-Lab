package vaults

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"modernc.org/sqlite"
)

type pair struct {
	Key   string `json:"k" bson:"_id"`
	Value string `json:"v" bson:"v"`
}

func openSQL(c connection, path string, read bool) (*sql.DB, error) {
	host := "127.0.0.1:" + strconv.Itoa(c.Port)
	switch c.Engine {
	case "sqlite":
		mode := "mode=rw&_pragma=trusted_schema(0)"
		if read {
			mode = "mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)"
		}
		u := url.URL{Scheme: "file", Path: path, RawQuery: mode}
		return sql.Open("sqlite", u.String())
	case "postgresql":
		u := url.URL{Scheme: "postgres", Host: host, User: url.UserPassword(c.User, c.Password), Path: "/" + c.Database, RawQuery: "sslmode=disable&connect_timeout=2"}
		if read {
			u.RawQuery += "&options=-c%20default_transaction_read_only%3Don"
		}
		return sql.Open("postgres", u.String())
	case "mysql", "mariadb":
		cfg := mysql.NewConfig()
		cfg.Net, cfg.Addr, cfg.User, cfg.Passwd, cfg.DBName = "tcp", host, c.User, c.Password, c.Database
		cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 2*time.Second, 3*time.Second, 3*time.Second
		if read {
			cfg.Params = map[string]string{"transaction_read_only": "1"}
			if c.Engine == "mariadb" {
				cfg.Params = map[string]string{"tx_read_only": "1"}
			}
		}
		connector, err := mysql.NewConnector(cfg)
		if err != nil {
			return nil, err
		}
		return sql.OpenDB(connector), nil
	}
	return nil, denied
}

func (m manager) adminSQL(dbName string) (*sql.DB, error) {
	c := m.source
	c.User, c.Password = m.admin.User, m.admin.Password
	if dbName != "" {
		c.Database = dbName
	}
	return openSQL(c, "", false)
}

func statements(ctx context.Context, db *sql.DB, queries ...string) error {
	for _, q := range queries {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return denied
		}
	}
	return nil
}
func (m manager) sqlCreate(ctx context.Context, w workspace, snap []byte) error {
	if m.source.Engine == "sqlite" {
		path := m.path(w.DB, "db")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if snap != nil {
			_, err = f.Write(snap)
		}
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return denied
		}
		db, err := openSQL(m.source, path, false)
		if err != nil {
			return err
		}
		defer db.Close()
		if snap == nil {
			return statements(ctx, db, `CREATE TABLE records(k TEXT PRIMARY KEY NOT NULL,v TEXT NOT NULL) STRICT`)
		}
		var status string
		if db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&status) != nil || status != "ok" {
			return denied
		}
		return nil
	}
	admin, err := m.adminSQL("")
	if err != nil {
		return err
	}
	defer admin.Close()
	pg := m.source.Engine == "postgresql"
	create := "CREATE DATABASE " + w.DB
	if !pg {
		create += " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
	}
	if err = statements(ctx, admin, create); err != nil {
		return err
	}
	db, err := m.adminSQL(w.DB)
	if err != nil {
		return err
	}
	defer db.Close()
	table := "CREATE TABLE records(k VARCHAR(64) PRIMARY KEY,v TEXT NOT NULL)"
	if pg {
		if err = statements(ctx, db, "REVOKE ALL ON DATABASE "+w.DB+" FROM PUBLIC", "REVOKE CREATE ON SCHEMA public FROM PUBLIC", table); err != nil {
			return err
		}
	} else if err = statements(ctx, db, table+" ENGINE=InnoDB"); err != nil {
		return err
	}
	if snap != nil {
		var rows []pair
		if json.Unmarshal(snap, &rows) != nil {
			return denied
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, p := range rows {
			if _, err = tx.ExecContext(ctx, insertSQL(pg), p.Key, p.Value); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	for _, a := range []account{w.Reader, w.App} {
		rights := "SELECT"
		if a == w.App {
			rights += ", INSERT, UPDATE, DELETE"
		}
		if pg {
			err = statements(ctx, db, "CREATE ROLE "+a.User+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD '"+a.Password+"'", "GRANT CONNECT ON DATABASE "+w.DB+" TO "+a.User, "GRANT USAGE ON SCHEMA public TO "+a.User, "GRANT "+rights+" ON TABLE public.records TO "+a.User)
		} else {
			user := "'" + a.User + "'@'127.0.0.1'"
			err = statements(ctx, db, "CREATE USER "+user+" IDENTIFIED BY '"+a.Password+"'", "GRANT "+rights+" ON "+w.DB+".records TO "+user)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func insertSQL(pg bool) string {
	if pg {
		return "INSERT INTO public.records(k,v) VALUES($1,$2)"
	}
	return "INSERT INTO records(k,v) VALUES(?,?)"
}

func (m manager) onlineBackup(ctx context.Context, w workspace) ([]byte, error) {
	db, err := openSQL(m.source, m.path(w.DB, "db"), true)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	f, err := os.CreateTemp(m.root, ".backup-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	f.Close()
	err = conn.Raw(func(driver any) error {
		source, ok := driver.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return denied
		}
		b, err := source.NewBackup(f.Name())
		if err != nil {
			return err
		}
		for more := true; more; {
			if ctx.Err() != nil || b.PageCount() > 2048 {
				b.Finish()
				return denied
			}
			more, err = b.Step(64)
			if err != nil {
				b.Finish()
				return err
			}
		}
		return b.Finish()
	})
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(f.Name())
	if err != nil || info.Size() > 8<<20 {
		return nil, denied
	}
	return os.ReadFile(f.Name())
}

func sqlPage(ctx context.Context, c connection, path, object string, offset, limit int) ([]map[string]any, error) {
	db, err := openSQL(c, path, true)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	parts := strings.Split(object, ".")
	quote := `"`
	if c.Engine == "mysql" || c.Engine == "mariadb" {
		quote = "`"
	}
	if c.Engine == "postgresql" {
		if len(parts) == 1 {
			parts = []string{"public", object}
		}
	} else if len(parts) != 1 {
		return nil, denied
	}
	for i, part := range parts {
		parts[i] = quote + part + quote
	}
	order := "1"
	if object == "records" && path != "" && c.Engine != "sqlite" {
		order = "k"
	}
	q := fmt.Sprintf("SELECT * FROM %s ORDER BY %s LIMIT %d OFFSET %d", strings.Join(parts, "."), order, limit, offset)
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil || len(cols) > 64 {
		return nil, denied
	}
	var result []map[string]any
	total := 0
	for rows.Next() {
		vals := make([]any, len(cols))
		dest := make([]any, len(cols))
		for i := range vals {
			dest[i] = &vals[i]
		}
		if rows.Scan(dest...) != nil {
			return nil, denied
		}
		row := map[string]any{}
		for i, col := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			row[col] = vals[i]
		}
		b, err := json.Marshal(row)
		total += len(b)
		if err != nil || total > 8<<20 {
			return nil, denied
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
