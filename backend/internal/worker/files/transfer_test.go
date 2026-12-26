package files

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
	"homelabs/internal/modules/storage"
)

func TestConcurrentReplacement(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "HomeLabsFiles")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "outside"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "file")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(name, []byte("public"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside", link); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	done := make(chan error, 1)
	go func() {
		for range 500 {
			if err := unix.Renameat2(unix.AT_FDCWD, name, unix.AT_FDCWD, link, unix.RENAME_EXCHANGE); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for range 500 {
		data, err := apply(int(f.Fd()), storage.Change{Action: "download", Path: "file"}, nil)
		if err == nil && string(data) != "public" {
			t.Error("unexpected data")
			break
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRestrictedWorkspace(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "HomeLabsFiles")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	run := func(action, name, target string, data []byte, ok bool) string {
		t.Helper()
		result, err := apply(int(f.Fd()), storage.Change{Action: action, Path: name, Target: target}, data)
		if (err == nil) != ok {
			t.Fatal(action, name, err)
		}
		return string(result)
	}
	run("upload", "a", "", []byte("kept"), true)
	run("upload", "a", "", []byte("lost"), false)
	if run("download", "a", "", nil, true) != "kept" {
		t.Fatal("overwritten")
	}
	for _, name := range []string{"../a", "/etc/passwd", "a/../../b", "..%2Fa", "x\\.\\a", "backup.sql", "private.key", "credentials.json", "a/.env", "x\x00y"} {
		run("upload", name, "", []byte("x"), false)
		run("move", "a", name, nil, false)
	}
	run("extract", "a", "", nil, false)
	run("upload", "large", "", make([]byte, storage.Limit+1), false)
	if err := os.Truncate(filepath.Join(root, "a"), quota); err != nil {
		t.Fatal(err)
	}
	run("upload", "b", "", []byte("x"), false)
	if err := os.Truncate(filepath.Join(root, "a"), 1); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(root, "a"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	run("download", "link", "", nil, false)
	run("trash", "a", "", nil, false)
}
