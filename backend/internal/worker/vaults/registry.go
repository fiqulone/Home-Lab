package vaults

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"homelabs/internal/modules/database"
)

var denied = errors.New("database unavailable")

type connection struct {
	Dedicated                            bool
	ID, Engine, User, Password, Database string
	Port, Index                          int
}

func (c connection) valid() bool {
	if !database.ID.MatchString(c.ID) || c.Dedicated && c.Engine != "redis" {
		return false
	}
	if c.Engine == "sqlite" {
		return c.User == "" && c.Password == "" && c.Database == "" && c.Port == 0 && c.Index == 0
	}
	if c.Port < 1024 || c.Port > 65535 || !strings.HasPrefix(c.User, "hl_read_") || !database.ID.MatchString(c.User) || len(c.User) > 32 || c.Password == "" || len(c.Password) > 512 || strings.ContainsAny(c.Password, "\x00\r\n") {
		return false
	}
	switch c.Engine {
	case "redis":
		return c.Database == "" && c.Index >= 0 && c.Index <= 15
	case "mysql", "mariadb", "postgresql", "mongodb":
		return database.ID.MatchString(c.Database) && c.Index == 0
	}
	return false
}

func registry(raw []byte) ([]connection, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var list []connection
	if dec.Decode(&list) != nil || dec.Decode(new(any)) != io.EOF || list == nil || len(list) > 64 {
		return nil, denied
	}
	seen := map[string]bool{}
	for _, c := range list {
		if !c.valid() || seen[c.ID] {
			return nil, denied
		}
		seen[c.ID] = true
	}
	return list, nil
}

func Read(id, target string) ([]byte, error) {
	list, err := configured()
	if err != nil || id != "" && !database.ID.MatchString(id) {
		return nil, denied
	}
	return report(list, id, target)
}

func configured() ([]connection, error) {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if !filepath.IsAbs(dir) {
		return nil, denied
	}
	path := filepath.Join(dir, "homelabs-vaults")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		return nil, denied
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, denied
	}
	defer clear(raw)
	return registry(raw)
}

func fingerprint(c connection) string {
	c.Password = ""
	b, _ := json.Marshal(c)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func report(list []connection, id, expected string) ([]byte, error) {
	result := []database.Reference{}
	for _, c := range list {
		if id != "" && id != c.ID {
			continue
		}
		ref := database.Reference{Entry: database.Entry{ID: c.ID, Engine: c.Engine}}
		ref.Target = fingerprint(c)
		if expected != "" {
			if ref.Target != expected || id == "" {
				return nil, denied
			}
			ctx, cancel := context.WithTimeout(context.Background(), 1400*time.Millisecond)
			defer cancel()
			catalog := database.Catalog{Objects: []string{}}
			if run(ctx, c, &catalog) != nil {
				return nil, denied
			}
			return json.Marshal(catalog)
		}
		if id != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 1400*time.Millisecond)
			ok := probe(ctx, c) == nil
			cancel()
			ref.Online = &ok
		}
		result = append(result, ref)
	}
	if expected != "" {
		return nil, denied
	}
	return json.Marshal(result)
}
