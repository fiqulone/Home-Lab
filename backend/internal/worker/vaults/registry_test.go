package vaults

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"homelabs/internal/modules/database"
)

func TestRegistry(t *testing.T) {
	for _, raw := range []string{`[{"id":"../bad","engine":"sqlite"}]`, `[{"id":"demo","engine":"sqlite","password":"x"}]`, `[{"id":"demo","engine":"sqlite","host":"remote"}]`, `[{"id":"a","engine":"sqlite"},{"id":"a","engine":"sqlite"}]`, `[{"id":"app","engine":"mysql","port":3306,"database":"foo","user":"root","password":"x"}]`} {
		if _, err := registry([]byte(raw)); err == nil {
			t.Fatal("unsafe registry")
		}
	}
	for _, engine := range []string{"mysql", "mariadb", "postgresql", "mongodb", "redis"} {
		c := connection{ID: "demo", Engine: engine, User: "hl_read_demo", Password: rand.Text(), Database: "demo", Port: 12345}
		if engine == "redis" {
			c.Database = ""
		}
		if !c.valid() {
			t.Fatal(engine)
		}
		raw, err := report([]connection{c}, "", "")
		if err != nil || bytes.Contains(raw, []byte(c.Password)) || bytes.Contains(raw, []byte(c.User)) {
			t.Fatal("credential exposure")
		}
		if _, err = report([]connection{c}, c.ID, "changed"); err == nil {
			t.Fatal("changed target")
		}
	}
}

func TestSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE notes(id INTEGER PRIMARY KEY, message TEXT)"); err != nil {
		t.Fatal(err)
	}
	c := database.Catalog{}
	if err = sqliteProbe(t.Context(), path, &c); err != nil || len(c.Objects) != 1 || c.Objects[0] != "notes" {
		t.Fatal(c, err)
	}
	for i := range 101 {
		if _, err = db.Exec(fmt.Sprintf("CREATE TABLE entry%d(id INTEGER)", i)); err != nil {
			t.Fatal(err)
		}
	}
	c = database.Catalog{}
	if err = sqliteProbe(t.Context(), path, &c); err != nil || !c.Truncated || len(c.Objects) != 100 {
		t.Fatal(err)
	}
	if err = os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	if sqliteProbe(t.Context(), path+".link", nil) == nil {
		t.Fatal("symlink")
	}
	if err = os.Link(path, path+".hard"); err != nil {
		t.Fatal(err)
	}
	if sqliteProbe(t.Context(), path, nil) == nil {
		t.Fatal("hardlink")
	}
}

func TestRedisACL(t *testing.T) {
	binary := os.Getenv("HL_TEST_REDIS")
	if binary == "" {
		t.Skip("requires redis-server")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	root := t.TempDir()
	pass := rand.Text()
	cfg := filepath.Join(root, "redis.conf")
	admin := account{"hl_manage_demo", rand.Text()}
	acl := filepath.Join(root, "users.acl")
	if err = os.WriteFile(acl, []byte("user default off\nuser hl_read_demo on >"+pass+" ~* -@all +ping +scan\nuser "+admin.User+" on >"+admin.Password+" -@all +acl|getuser +acl|setuser +acl|save\n"), 0600); err != nil {
		t.Fatal(err)
	}
	config := "bind 127.0.0.1\nport " + strconv.Itoa(port) + "\nsave \"\"\naclfile " + acl + "\n"
	if err = os.WriteFile(cfg, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, cfg)
	cmd.Dir = root
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	c := connection{ID: "demo", Engine: "redis", Port: port, User: "hl_read_demo", Password: pass, Dedicated: true}
	ctx := t.Context()
	for limit := time.Now().Add(3 * time.Second); probe(ctx, c) != nil; {
		if time.Now().After(limit) {
			t.Fatal("redis unavailable")
		}
		time.Sleep(25 * time.Millisecond)
	}
	raw, err := report([]connection{c}, "", "")
	var refs []database.Reference
	if err != nil || json.Unmarshal(raw, &refs) != nil || len(refs) != 1 {
		t.Fatal("registry")
	}
	raw, err = report([]connection{c}, c.ID, refs[0].Target)
	if err != nil || !bytes.Contains(raw, []byte(`"objects":[]`)) {
		t.Fatal("scan", err)
	}
	client := redis.NewClient(&redis.Options{Addr: l.Addr().String(), Username: c.User, Password: pass})
	defer client.Close()
	if err = client.Set(ctx, "test", "data", 0).Err(); err == nil || !bytes.Contains([]byte(err.Error()), []byte("NOPERM")) {
		t.Fatal("expected ACL rejection")
	}
	testManaged(t, c, admin)
	c.Password = rand.Text()
	if probe(ctx, c) == nil {
		t.Fatal("wrong password accepted")
	}
}
