package database

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type Input struct {
	Name        string `json:"name"`
	Object      string `json:"object"`
	Offset      int    `json:"offset"`
	Confirm     string `json:"confirm"`
	Destination string `json:"destination"`
	Key         string `json:"key"`
	Value       string `json:"value"`
	Backup      bool   `json:"backup"`
}

type Request struct {
	ID, Target, Action string
	Input
}

type Workspace struct {
	Name     string `json:"name"`
	Database string `json:"database"`
	Snapshot bool   `json:"snapshot"`
}

type Result struct {
	JobID      string           `json:"jobId,omitempty"`
	Database   string           `json:"database,omitempty"`
	Workspaces []Workspace      `json:"workspaces,omitempty"`
	User       string           `json:"user,omitempty"`
	Password   string           `json:"password,omitempty"`
	Rows       []map[string]any `json:"rows,omitempty"`
	More       bool             `json:"more,omitempty"`
}

var workspace = regexp.MustCompile(`^[a-z][a-z0-9]{0,19}$`)
var object = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,60}(\.[A-Za-z_][A-Za-z0-9_]{0,60})?$`)
var key = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func (r Request) Read() bool {
	return r.Action == "catalog" || r.Action == "rows" || r.Action == "query" || r.Action == "export"
}
func (r Request) Scope() string {
	if r.Name != "" {
		return "managed:" + r.Name
	}
	return r.Object
}
func (r Request) Valid() bool {
	if !ID.MatchString(r.ID) || len(r.Target) != 64 {
		return false
	}
	if r.Read() {
		if r.Action == "catalog" {
			return r.Input == (Input{})
		}
		if r.Offset < 0 || r.Offset > 10000 || r.Input != (Input{Name: r.Name, Object: r.Object, Offset: r.Offset}) {
			return false
		}
		if r.Name != "" {
			return workspace.MatchString(r.Name) && r.Object == "records"
		}
		return object.MatchString(r.Object)
	}
	if !workspace.MatchString(r.Name) || r.Confirm != r.Name {
		return false
	}
	expected := Input{Name: r.Name, Confirm: r.Name}
	switch r.Action {
	case "create", "credentials/reveal", "credentials/rotate", "backup":
	case "restore":
		if !workspace.MatchString(r.Destination) || r.Destination == r.Name {
			return false
		}
		expected.Destination = r.Destination
	case "insert":
		if !key.MatchString(r.Key) || len(r.Value) > 512 || !utf8.ValidString(r.Value) || strings.ContainsRune(r.Value, 0) {
			return false
		}
		expected.Key, expected.Value, expected.Backup = r.Key, r.Value, true
	default:
		return false
	}
	return r.Input == expected
}
