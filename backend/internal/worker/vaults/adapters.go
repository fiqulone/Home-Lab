package vaults

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"homelabs/internal/modules/database"
	_ "modernc.org/sqlite"
)

func probe(ctx context.Context, c connection) error {
	return run(ctx, c, nil)
}

func run(ctx context.Context, c connection, catalog *database.Catalog) error {
	if !c.valid() {
		return denied
	}
	host := "127.0.0.1:" + strconv.Itoa(c.Port)
	switch c.Engine {
	case "sqlite":
		return local(ctx, "/var/lib/homelabs-databases", c.ID, catalog)
	case "mysql", "mariadb":
		cfg := mysql.NewConfig()
		cfg.Net, cfg.Addr, cfg.User, cfg.Passwd, cfg.DBName = "tcp", host, c.User, c.Password, c.Database
		cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = time.Second, time.Second, time.Second
		connector, err := mysql.NewConnector(cfg)
		if err != nil {
			return denied
		}
		db := sql.OpenDB(connector)
		defer db.Close()
		var version string
		if err = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil || strings.Contains(strings.ToLower(version), "mariadb") != (c.Engine == "mariadb") {
			return denied
		}
		if catalog != nil {
			return tables(ctx, db, catalog, `SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() ORDER BY TABLE_NAME LIMIT 101`)
		}
		return nil
	case "postgresql":
		endpoint := url.URL{Scheme: "postgres", Host: host, User: url.UserPassword(c.User, c.Password), Path: "/" + c.Database, RawQuery: "sslmode=disable&connect_timeout=1&options=-c%20default_transaction_read_only%3Don"}
		db, err := sql.Open("postgres", endpoint.String())
		if err != nil {
			return denied
		}
		defer db.Close()
		if catalog != nil {
			return tables(ctx, db, catalog, `SELECT quote_ident(table_schema)||'.'||quote_ident(table_name) FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema') ORDER BY 1 LIMIT 101`)
		}
		return db.PingContext(ctx)
	case "mongodb":
		client, err := mongo.Connect(options.Client().SetHosts([]string{host}).SetDirect(true).SetAuth(options.Credential{AuthSource: c.Database, Username: c.User, Password: c.Password}).SetServerSelectionTimeout(time.Second).SetMaxPoolSize(1))
		if err != nil {
			return denied
		}
		defer client.Disconnect(ctx)
		if catalog != nil {
			cur, err := client.Database(c.Database).ListCollections(ctx, bson.D{}, options.ListCollections().SetNameOnly(true).SetAuthorizedCollections(true).SetBatchSize(101))
			if err != nil {
				return denied
			}
			defer cur.Close(ctx)
			for cur.Next(ctx) {
				var doc struct {
					Name string `bson:"name"`
				}
				if cur.Decode(&doc) != nil {
					return denied
				}
				if !appendObject(catalog, doc.Name) {
					break
				}
			}
			return cur.Err()
		}
		return client.Ping(ctx, nil)
	case "redis":
		if catalog != nil && !c.Dedicated {
			return denied
		}
		client := redis.NewClient(&redis.Options{Addr: host, Username: c.User, Password: c.Password, DB: c.Index, MaxRetries: -1, PoolSize: 1, DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second, ContextTimeoutEnabled: true})
		defer client.Close()
		if catalog != nil {
			keys, next, err := client.Scan(ctx, 0, "*", 100).Result()
			if err != nil {
				return denied
			}
			catalog.Truncated = next != 0
			for _, key := range keys {
				if !appendObject(catalog, key) {
					break
				}
			}
			return nil
		}
		return client.Ping(ctx).Err()
	}
	return denied
}

func local(ctx context.Context, root, id string, catalog *database.Catalog) error {
	if !database.ID.MatchString(id) {
		return denied
	}
	dir, err := os.Lstat(root)
	if err != nil || !dir.IsDir() || dir.Mode().Perm()&0022 != 0 || dir.Sys().(*syscall.Stat_t).Uid != 0 {
		return denied
	}
	return sqliteProbe(ctx, filepath.Join(root, id+".db"), catalog)
}

func sqliteProbe(ctx context.Context, path string, catalog *database.Catalog) error {
	file, err := os.Lstat(path)
	if err != nil || !file.Mode().IsRegular() || file.Sys().(*syscall.Stat_t).Nlink != 1 || file.Size() < 100 {
		return denied
	}
	endpoint := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)"}
	db, err := sql.Open("sqlite", endpoint.String())
	if err != nil {
		return denied
	}
	defer db.Close()
	if catalog != nil {
		return tables(ctx, db, catalog, `SELECT name FROM sqlite_schema WHERE type IN ('table','view') AND name NOT GLOB 'sqlite_*' ORDER BY name LIMIT 101`)
	}
	var version int
	return db.QueryRowContext(ctx, "PRAGMA schema_version").Scan(&version)
}

func appendObject(c *database.Catalog, name string) bool {
	if len(c.Objects) >= 100 || len(name) > 192 || strings.ContainsAny(name, "\x00\r\n") {
		c.Truncated = true
		return false
	}
	c.Objects = append(c.Objects, name)
	return true
}

func tables(ctx context.Context, db *sql.DB, c *database.Catalog, query string) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return denied
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if rows.Scan(&name) != nil {
			return denied
		}
		if !appendObject(c, name) {
			break
		}
	}
	return rows.Err()
}
