package recovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicy(t *testing.T) {
	const id = "abababab-abab-abab-abab-abababababab"
	key := strings.Repeat("a", 64)
	p := Policy{Volumes: map[string]uint64{id: 100}, Containers: map[string][]string{key: {id}}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]string{nil, {id, id}, {"other"}} {
		p.Containers[key] = required
		if p.Validate() == nil {
			t.Fatal("invalid dependency accepted")
		}
	}
	p.Containers = nil
	p.Volumes["../disk"] = 100
	if p.Validate() == nil {
		t.Fatal("path accepted")
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	var p Policy
	if err := Load(path, os.Geteuid(), &p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, path+"-link"); err != nil {
		t.Fatal(err)
	}
	if Load(path+"-link", os.Geteuid(), &p) == nil || Load(path, os.Geteuid()+1, &p) == nil {
		t.Fatal("owner or symlink bypass")
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if Load(path, os.Geteuid(), &p) == nil {
		t.Fatal("insecure file accepted")
	}
}
