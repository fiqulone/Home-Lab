package storage

import (
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Listing struct {
	Volume Approved
	Folder string
}

type Entry struct {
	Name      string    `json:"name"`
	Directory bool      `json:"directory"`
	Size      int64     `json:"size"`
	Modified  time.Time `json:"modified"`
}

type Page struct {
	Items     []Entry `json:"items"`
	Truncated bool    `json:"truncated"`
}

func ValidFolder(path string) bool {
	if path == "" {
		return true
	}
	if len(path) > 1024 || !utf8.ValidString(path) || strings.Count(path, "/") >= 32 || strings.ContainsAny(path, `%\`) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if protected(part) {
			return false
		}
		if part == "" || len(part) > 255 || part[0] == '.' || strings.IndexFunc(part, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return false
		}
	}
	return true
}

func protected(name string) bool {
	n := strings.ToLower(name)
	for _, key := range []string{"credential", "password", "backup", "secret", "token", "keystore", "id_rsa", "id_ed25519", "authorized_keys", "docker.sock", "homelabs-master"} {
		if strings.Contains(n, key) {
			return true
		}
	}
	switch path.Ext(n) {
	case ".pem", ".key", ".p12", ".pfx", ".kdbx", ".env", ".db", ".sqlite", ".sqlite3", ".bak":
		return true
	}
	return false
}

const Limit = 1 << 20

type Change struct {
	Action string `json:"action"`
	Path   string `json:"path"`
	Target string `json:"target,omitempty"`
}

type Transfer struct {
	Volume Approved
	Change
}

func (c Change) Read() bool { return c.Action == "preview" || c.Action == "download" }

func (c Change) Valid() bool {
	if c.Path == "" || !ValidFolder(c.Path) || !ValidFolder(c.Target) {
		return false
	}
	switch c.Action {
	case "preview", "download", "upload", "mkdir", "trash":
		return c.Target == ""
	case "rename":
		return c.Target != "" && c.Path != c.Target && path.Dir(c.Path) == path.Dir(c.Target)
	case "move", "copy":
		return c.Target != "" && c.Path != c.Target && !strings.HasPrefix(c.Target, c.Path+"/")
	}
	return false
}
