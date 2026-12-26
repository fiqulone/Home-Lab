package vaults

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"homelabs/internal/modules/database"
)

func TestManagedSQLite(t *testing.T) {
	testManaged(t, connection{ID: "demo", Engine: "sqlite"}, account{})
}

func TestPageBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	c := connection{ID: "demo", Engine: "sqlite"}
	db, err := openSQL(c, path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if err = statements(ctx, db, "CREATE TABLE records(k INTEGER PRIMARY KEY,v TEXT)", `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<26) INSERT INTO records SELECT i,'ok' FROM n`); err != nil {
		t.Fatal(err)
	}
	r := database.Request{Action: "query", Input: database.Input{Name: "alpha", Object: "records"}}
	first, err := query(ctx, c, path, r)
	if err != nil || !first.More || len(first.Rows) != 25 {
		t.Fatal("first page", err)
	}
	r.Offset = 25
	last, err := query(ctx, c, path, r)
	if err != nil || last.More || len(last.Rows) != 1 || last.Rows[0]["k"] != int64(26) {
		t.Fatal("last page", err)
	}
	if _, err = db.Exec("UPDATE records SET v=hex(zeroblob(70000)) WHERE k=26"); err != nil {
		t.Fatal(err)
	}
	if _, err = query(ctx, c, path, r); err == nil {
		t.Fatal("oversized response")
	}
}

func TestManagedServer(t *testing.T) {
	engine := os.Getenv("HL_TEST_ENGINE")
	if engine == "" {
		t.Skip("requires isolated database")
	}
	port, err := strconv.Atoi(os.Getenv("HL_TEST_DB_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(os.Getenv("HL_TEST_DB_SECRET"))
	if err != nil {
		t.Fatal(err)
	}
	testManaged(t, connection{ID: "demo", Engine: engine, Database: "demo", Port: port}, account{"hl_manage_demo", string(b)})
}

func testManaged(t *testing.T, c connection, admin account) {
	t.Helper()
	key := make([]byte, 32)
	rand.Read(key)
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCMWithRandomNonce(block)
	m := manager{root: filepath.Join(t.TempDir(), "private"), key: aead, source: c, admin: admin}
	ctx := t.Context()
	use := func(action string, in database.Input, success bool) database.Result {
		t.Helper()
		r := database.Request{ID: c.ID, Target: fingerprint(c), Action: action, Input: in}
		if !r.Read() {
			r.Confirm = in.Name
		}
		out, err := m.execute(ctx, r)
		if (err == nil) != success {
			t.Fatalf("%s expected success %v error type %T", action, success, err)
		}
		return out
	}
	base := database.Input{Name: "alpha"}
	use("create", base, true)
	w, err := m.load(base.Name)
	if err != nil {
		t.Fatal(err)
	}
	reader := w
	reader.App = w.Reader
	if c.Engine == "sqlite" {
		db, err := openSQL(c, m.path(w.DB, "db"), true)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec("INSERT INTO records VALUES('blocked','data')"); err == nil {
			t.Fatal("sqlite write")
		}
	} else if m.insert(ctx, reader, pair{"blocked", "data"}) == nil {
		t.Fatal("reader write")
	}
	use("create", base, false)
	use("credentials/reveal", base, c.Engine != "sqlite")
	if c.Engine != "sqlite" {
		before := use("credentials/reveal", base, true)
		raw, _ := os.ReadFile(m.path("alpha", "meta"))
		if len(before.Password) < 28 || bytes.Contains(raw, []byte(before.Password)) {
			t.Fatal("secret storage")
		}
		use("credentials/rotate", base, true)
		if m.insert(ctx, w, pair{"expired", "data"}) == nil {
			t.Fatal("old password accepted")
		}
		after := use("credentials/reveal", base, true)
		if before.Password == after.Password || before.User != after.User {
			t.Fatal("rotation")
		}
	}
	input := database.Input{Name: "alpha", Key: "first", Value: "abc"}
	use("insert", input, false)
	input.Backup = true
	use("insert", input, true)
	use("insert", input, false)
	use("backup", base, true)
	input.Key = "second"
	use("insert", input, true)
	use("restore", database.Input{Name: "alpha", Destination: "beta"}, true)
	use("restore", database.Input{Name: "alpha", Destination: "beta"}, false)
	for name, count := range map[string]int{"alpha": 2, "beta": 1} {
		page := use("query", database.Input{Name: name, Object: "records"}, true)
		if len(page.Rows) != count || page.Rows[0]["v"] != "abc" {
			t.Fatal("isolation", name, len(page.Rows))
		}
	}
	use("query", database.Input{Name: "beta", Object: "records;DROP TABLE records"}, false)
	use("query", database.Input{Name: "beta", Object: "records", Offset: 10001}, false)
	if err := os.WriteFile(m.path("alpha", "snapshot"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	use("restore", database.Input{Name: "alpha", Destination: "gamma"}, false)
	if len(use("catalog", database.Input{}, true).Workspaces) != 2 {
		t.Fatal("catalog")
	}
}
