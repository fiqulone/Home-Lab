package vaults

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"homelabs/internal/modules/database"
)

type account struct{ User, Password string }
type workspace struct {
	Name, DB    string
	App, Reader account
}
type manager struct {
	root   string
	key    cipher.AEAD
	source connection
	admin  account
}

func credential(name string) ([]byte, error) {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if !filepath.IsAbs(dir) {
		return nil, denied
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		return nil, denied
	}
	return os.ReadFile(path)
}

func Execute(ctx context.Context, r database.Request) (database.Result, error) {
	var empty database.Result
	if !r.Valid() {
		return empty, denied
	}
	list, err := configured()
	if err != nil {
		return empty, denied
	}
	for _, c := range list {
		if c.ID != r.ID || fingerprint(c) != r.Target {
			continue
		}
		m := manager{source: c, root: filepath.Join("/var/lib/homelabs-vaults", r.Target)}
		if r.Read() && r.Name == "" && r.Action != "catalog" {
			return query(ctx, c, "", r)
		}
		raw, err := credential("homelabs-vault-key")
		if err != nil || len(raw) != 32 {
			return empty, denied
		}
		defer clear(raw)
		block, err := aes.NewCipher(raw)
		if err != nil {
			return empty, denied
		}
		m.key, err = cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return empty, denied
		}
		if !r.Read() && c.Engine != "sqlite" {
			data, e := credential("homelabs-vault-admin")
			if e != nil {
				return empty, denied
			}
			defer clear(data)
			var admins map[string]account
			if json.Unmarshal(data, &admins) != nil {
				return empty, denied
			}
			m.admin = admins[c.ID]
			if !strings.HasPrefix(m.admin.User, "hl_manage_") || !database.ID.MatchString(m.admin.User) || m.admin.Password == "" {
				return empty, denied
			}
		}
		return m.execute(ctx, r)
	}
	return empty, denied
}

func (m manager) path(name, kind string) string { return filepath.Join(m.root, name+"."+kind) }
func (m manager) seal(name, kind string, data []byte) error {
	path := m.path(name, kind)
	b := m.key.Seal(nil, nil, data, []byte(path))
	f, err := os.CreateTemp(m.root, ".sealed-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(m.root)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func (m manager) open(name, kind string) ([]byte, error) {
	path := m.path(name, kind)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 9<<20 {
		return nil, denied
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, denied
	}
	return m.key.Open(nil, nil, b, []byte(path))
}
func (m manager) load(name string) (workspace, error) {
	var w workspace
	b, err := m.open(name, "meta")
	if err != nil || json.Unmarshal(b, &w) != nil || w.Name != name {
		return workspace{}, denied
	}
	return w, nil
}
func secret() string { return rand.Text() + rand.Text()[:10] }
func (m manager) provision(ctx context.Context, name string, snap []byte) (workspace, error) {
	w := workspace{Name: name, DB: "hl" + strings.ToLower(rand.Text()[:18])}
	if _, err := os.Lstat(m.path(name, "meta")); !os.IsNotExist(err) {
		return w, denied
	}
	if m.source.Engine != "sqlite" {
		w.App = account{"app" + strings.ToLower(rand.Text()[:18]), secret()}
		w.Reader = account{"hl_read_" + strings.ToLower(rand.Text()[:18]), secret()}
	}
	b, _ := json.Marshal(w)
	if _, err := os.Lstat(m.path(name, "pending")); !os.IsNotExist(err) {
		return w, denied
	}
	if err := m.seal(name, "pending", b); err != nil {
		return w, err
	}
	if err := m.create(ctx, w, snap); err != nil {
		return w, err
	}
	if err := m.seal(name, "meta", b); err != nil {
		return w, err
	}
	return w, os.Remove(m.path(name, "pending"))
}
func (m manager) execute(ctx context.Context, r database.Request) (database.Result, error) {
	var out database.Result
	if !r.Valid() || r.Target != fingerprint(m.source) || r.ID != m.source.ID {
		return out, denied
	}
	if err := os.Mkdir(m.root, 0700); err != nil && !os.IsExist(err) {
		return out, err
	}
	info, err := os.Lstat(m.root)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return out, denied
	}
	lock, err := os.Open(m.root)
	if err != nil {
		return out, err
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return out, denied
	}
	if r.Action == "catalog" {
		out.Database = m.source.Database
		if m.source.Engine == "sqlite" {
			out.Database = m.source.ID + ".db"
		}
		if m.source.Engine == "redis" {
			out.Database = "DB " + strconv.Itoa(m.source.Index)
		}
		entries, err := os.ReadDir(m.root)
		if err != nil {
			return out, err
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), ".meta")
			if !ok || !database.ID.MatchString(name) {
				continue
			}
			w, err := m.load(name)
			if err != nil {
				return out, err
			}
			_, err = os.Stat(m.path(name, "snapshot"))
			out.Workspaces = append(out.Workspaces, database.Workspace{Name: name, Database: m.label(w), Snapshot: err == nil})
		}
		return out, nil
	}
	if r.Action == "create" {
		w, err := m.provision(ctx, r.Name, nil)
		out.Database = m.label(w)
		return out, err
	}
	w, err := m.load(r.Name)
	if err != nil {
		return out, err
	}
	out.Database = m.label(w)
	switch r.Action {
	case "query", "rows", "export":
		c := m.client(w, w.Reader)
		if c.Engine == "redis" {
			c.Database = m.label(w)
		}
		return query(ctx, c, m.path(w.DB, "db"), r)
	case "credentials/reveal", "credentials/rotate":
		if m.source.Engine == "sqlite" {
			return out, denied
		}
		if r.Action == "credentials/reveal" {
			out.User, out.Password = w.App.User, w.App.Password
			return out, nil
		}
		w.App.Password = secret()
		b, _ := json.Marshal(w)
		if _, err = os.Lstat(m.path(w.Name, "pending")); !os.IsNotExist(err) {
			return out, denied
		}
		if err = m.seal(w.Name, "pending", b); err != nil {
			return out, err
		}
		if err = m.rotate(ctx, w); err != nil {
			return out, err
		}
		if err = m.seal(w.Name, "meta", b); err != nil {
			return out, err
		}
		return out, os.Remove(m.path(w.Name, "pending"))
	case "backup", "insert":
		snap, err := m.snapshot(ctx, w)
		if err != nil || len(snap) == 0 || len(snap) > 8<<20 {
			return out, denied
		}
		if err = m.seal(w.Name, "snapshot", snap); err != nil {
			return out, err
		}
		if _, err = m.open(w.Name, "snapshot"); err != nil {
			return out, err
		}
		if r.Action == "insert" {
			err = m.insert(ctx, w, pair{r.Key, r.Value})
		}
		return out, err
	case "restore":
		snap, err := m.open(w.Name, "snapshot")
		if err != nil {
			return out, err
		}
		restored, err := m.provision(ctx, r.Destination, snap)
		out.Database = m.label(restored)
		return out, err
	}
	return out, denied
}

func (m manager) label(w workspace) string {
	switch m.source.Engine {
	case "sqlite":
		return w.DB + ".db"
	case "redis":
		return w.DB + ":records"
	}
	return w.DB
}
func (m manager) client(w workspace, a account) connection {
	c := m.source
	c.User, c.Password = a.User, a.Password
	if c.Engine != "redis" {
		c.Database = w.DB
	}
	return c
}
