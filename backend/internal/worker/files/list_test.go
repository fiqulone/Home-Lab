package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEntries(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "HomeLabsFiles", "Foto keluarga")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"satu.jpg", ".env"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(base, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fd := int(f.Fd())
	page, err := entries(fd, "Foto keluarga")
	if err != nil || len(page.Items) != 1 || page.Items[0].Size != 3 || page.Items[0].Name != "satu.jpg" {
		t.Fatal(page, err)
	}
	for _, path := range []string{"/", "..", "Foto keluarga/link", "Foto keluarga/..", "%2e%2e", `.ssh`, `a\b`} {
		if _, err := entries(fd, path); err == nil {
			t.Fatal(path)
		}
	}
}
