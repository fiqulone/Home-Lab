package vaults

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"homelabs/internal/modules/database"
)

func redisClient(c connection) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: "127.0.0.1:" + strconv.Itoa(c.Port), Username: c.User, Password: c.Password, DB: c.Index, PoolSize: 1, MaxRetries: -1, ContextTimeoutEnabled: true, DialTimeout: time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second})
}

func (m manager) redisAccount(ctx context.Context, w workspace, rotate bool) error {
	if !m.source.Dedicated || m.source.Index != 0 {
		return denied
	}
	admin := redisClient(m.client(w, m.admin))
	defer admin.Close()
	for _, a := range []account{w.Reader, w.App} {
		if rotate && a == w.Reader {
			continue
		}
		exists, err := admin.Do(ctx, "ACL", "GETUSER", a.User).Result()
		if rotate && (err != nil || exists == nil) || !rotate && err != redis.Nil {
			return denied
		}
		args := []any{"ACL", "SETUSER", a.User, "reset", "on", ">" + a.Password, "~" + m.label(w), "+ping", "+hget", "+hgetall", "+hlen"}
		if a == w.App {
			args = append(args, "+hset", "+hsetnx", "+hdel")
		}
		if err = admin.Do(ctx, args...).Err(); err != nil {
			return err
		}
	}
	return admin.Do(ctx, "ACL", "SAVE").Err()
}

func mongoClient(c connection) (*mongo.Client, error) {
	return mongo.Connect(options.Client().SetHosts([]string{"127.0.0.1:" + strconv.Itoa(c.Port)}).SetDirect(true).SetAuth(options.Credential{AuthSource: c.Database, Username: c.User, Password: c.Password}).SetServerSelectionTimeout(time.Second).SetMaxPoolSize(1))
}

func (m manager) mongoAccount(ctx context.Context, w workspace, rotate bool) error {
	c := m.source
	c.User, c.Password = m.admin.User, m.admin.Password
	client, err := mongoClient(c)
	if err != nil {
		return err
	}
	defer client.Disconnect(ctx)
	db := client.Database(w.DB)
	if rotate {
		return db.RunCommand(ctx, bson.D{{Key: "updateUser", Value: w.App.User}, {Key: "pwd", Value: w.App.Password}}).Err()
	}
	if err = db.CreateCollection(ctx, "records"); err != nil {
		return err
	}
	for _, a := range []account{w.Reader, w.App} {
		actions := bson.A{"find"}
		if a == w.App {
			actions = append(actions, "insert", "update", "remove")
		}
		privilege := bson.M{"resource": bson.M{"db": w.DB, "collection": "records"}, "actions": actions}
		if err = db.RunCommand(ctx, bson.D{{Key: "createRole", Value: a.User}, {Key: "privileges", Value: bson.A{privilege}}, {Key: "roles", Value: bson.A{}}}).Err(); err != nil {
			return err
		}
		if err = db.RunCommand(ctx, bson.D{{Key: "createUser", Value: a.User}, {Key: "pwd", Value: a.Password}, {Key: "roles", Value: bson.A{a.User}}}).Err(); err != nil {
			return err
		}
	}
	return nil
}

func (m manager) create(ctx context.Context, w workspace, snap []byte) error {
	switch m.source.Engine {
	case "redis":
		if err := m.redisAccount(ctx, w, false); err != nil {
			return err
		}
	case "mongodb":
		if err := m.mongoAccount(ctx, w, false); err != nil {
			return err
		}
	default:
		return m.sqlCreate(ctx, w, snap)
	}
	if snap == nil {
		return nil
	}
	var rows []pair
	if json.Unmarshal(snap, &rows) != nil {
		return denied
	}
	if len(rows) == 0 {
		return nil
	}
	if m.source.Engine == "redis" {
		client := redisClient(m.client(w, w.App))
		defer client.Close()
		values := map[string]string{}
		for _, p := range rows {
			values[p.Key] = p.Value
		}
		return client.HSet(ctx, m.label(w), values).Err()
	}
	client, err := mongoClient(m.client(w, w.App))
	if err != nil {
		return err
	}
	defer client.Disconnect(ctx)
	_, err = client.Database(w.DB).Collection("records").InsertMany(ctx, rows)
	return err
}

func (m manager) rotate(ctx context.Context, w workspace) error {
	switch m.source.Engine {
	case "redis":
		return m.redisAccount(ctx, w, true)
	case "mongodb":
		return m.mongoAccount(ctx, w, true)
	case "postgresql", "mysql", "mariadb":
		admin, err := m.adminSQL("")
		if err != nil {
			return err
		}
		defer admin.Close()
		if m.source.Engine == "postgresql" {
			return statements(ctx, admin, "ALTER ROLE "+w.App.User+" PASSWORD '"+w.App.Password+"'")
		}
		return statements(ctx, admin, "ALTER USER '"+w.App.User+"'@'127.0.0.1' IDENTIFIED BY '"+w.App.Password+"'")
	}
	return denied
}

func (m manager) insert(ctx context.Context, w workspace, p pair) error {
	c := m.client(w, w.App)
	switch c.Engine {
	case "redis":
		client := redisClient(c)
		defer client.Close()
		ok, err := client.HSetNX(ctx, m.label(w), p.Key, p.Value).Result()
		if err != nil || !ok {
			return denied
		}
		return nil
	case "mongodb":
		client, err := mongoClient(c)
		if err != nil {
			return err
		}
		defer client.Disconnect(ctx)
		_, err = client.Database(w.DB).Collection("records").InsertOne(ctx, p)
		return err
	default:
		db, err := openSQL(c, m.path(w.DB, "db"), false)
		if err != nil {
			return err
		}
		defer db.Close()
		_, err = db.ExecContext(ctx, insertSQL(c.Engine == "postgresql"), p.Key, p.Value)
		return err
	}
}

func scanRows(ctx context.Context, c connection, path, object string, offset, limit int, snapshot bool) ([]map[string]any, error) {
	switch c.Engine {
	case "redis":
		client := redisClient(c)
		defer client.Close()
		if c.Database != "" {
			object = c.Database
		}
		count, err := client.HLen(ctx, object).Result()
		if err != nil || count > 1000 {
			return nil, denied
		}
		entries, err := client.HGetAll(ctx, object).Result()
		if err != nil || len(entries) > 1000 {
			return nil, denied
		}
		keys := make([]string, 0, len(entries))
		for k := range entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		rows := []map[string]any{}
		for i := offset; i < min(offset+limit, len(keys)); i++ {
			k := keys[i]
			rows = append(rows, map[string]any{"k": k, "v": entries[k]})
		}
		return rows, nil
	case "mongodb":
		client, err := mongoClient(c)
		if err != nil {
			return nil, err
		}
		defer client.Disconnect(ctx)
		if snapshot {
			session, err := client.StartSession(options.Session().SetSnapshot(true))
			if err != nil {
				return nil, err
			}
			defer session.EndSession(ctx)
			ctx = mongo.NewSessionContext(ctx, session)
		}
		cursor, err := client.Database(c.Database).Collection(object).Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetSkip(int64(offset)).SetLimit(int64(limit)).SetBatchSize(25))
		if err != nil {
			return nil, err
		}
		defer cursor.Close(ctx)
		var rows []map[string]any
		size := 0
		for cursor.Next(ctx) {
			size += len(cursor.Current)
			if size > 8<<20 {
				return nil, denied
			}
			var row map[string]any
			if cursor.Decode(&row) != nil {
				return nil, denied
			}
			rows = append(rows, row)
		}
		return rows, cursor.Err()
	default:
		return sqlPage(ctx, c, path, object, offset, limit)
	}
}

func query(ctx context.Context, c connection, path string, r database.Request) (database.Result, error) {
	var out database.Result
	if r.Name == "" {
		if c.Engine == "sqlite" {
			if local(ctx, "/var/lib/homelabs-databases", c.ID, nil) != nil {
				return out, denied
			}
			path = "/var/lib/homelabs-databases/" + c.ID + ".db"
		}
		if c.Engine == "redis" && !c.Dedicated {
			return out, denied
		}
	}
	rows, err := scanRows(ctx, c, path, r.Object, r.Offset, 26, false)
	if err != nil {
		return out, err
	}
	out.More = len(rows) > 25
	out.Rows = rows[:min(len(rows), 25)]
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > 120<<10 {
		return database.Result{}, denied
	}
	return out, nil
}

func (m manager) snapshot(ctx context.Context, w workspace) ([]byte, error) {
	if m.source.Engine == "sqlite" {
		return m.onlineBackup(ctx, w)
	}
	c := m.client(w, w.Reader)
	if c.Engine == "redis" {
		c.Database = m.label(w)
	}
	rows, err := scanRows(ctx, c, "", "records", 0, 1001, true)
	if err != nil || len(rows) > 1000 {
		return nil, denied
	}
	pairs := make([]pair, 0, len(rows))
	field := "k"
	if c.Engine == "mongodb" {
		field = "_id"
	}
	for _, row := range rows {
		k, ok := row[field].(string)
		v, valid := row["v"].(string)
		if !ok || !valid || len(row) != 2 || !utf8.ValidString(k) || !utf8.ValidString(v) {
			return nil, denied
		}
		pairs = append(pairs, pair{k, v})
	}
	return json.Marshal(pairs)
}
