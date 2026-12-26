package broker

import (
	"bytes"
	"os"
	"testing"

	"homelabs/internal/modules/storage"
)

func TestFilesVM(t *testing.T) {
	mode := os.Getenv("HOMELABS_VM_FILES")
	if mode == "" {
		t.Skip("isolated guest only")
	}
	const id = "11111111-2222-4333-8444-555555555555"
	a := storage.Approved{UUID: id, Manager: "panel", Path: "/mnt/homelabs/" + id, Capacity: 64 << 20, Filesystem: "ext4"}
	ctx := t.Context()
	if err := Check(ctx, "files"); err != nil {
		t.Fatal(err)
	}
	run := func(action, name, target string, data []byte, ok bool) []byte {
		t.Helper()
		result, err := Transfer(ctx, storage.Transfer{Volume: a, Change: storage.Change{Action: action, Path: name, Target: target}}, data)
		if (err == nil) != ok {
			t.Fatal(action, name, err)
		}
		return result
	}
	if mode == "bind" {
		run("download", "bind/passwd", "", nil, false)
		run("upload", "bind/file", "", []byte("test"), false)
		if _, err := Entries(ctx, storage.Listing{Volume: a, Folder: "bind"}); err == nil {
			t.Fatal("bind")
		}
		return
	}
	payload := bytes.Repeat([]byte("a"), storage.Limit)
	run("mkdir", "photos", "", nil, true)
	run("upload", "test.txt", "", payload, true)
	run("upload", "test.txt", "", []byte("lost"), false)
	run("rename", "test.txt", "new.txt", nil, true)
	run("copy", "new.txt", "photos/file.txt", nil, true)
	run("move", "new.txt", "photos/new.txt", nil, true)
	run("trash", "photos/new.txt", "", nil, true)
	page, err := Entries(ctx, storage.Listing{Volume: a, Folder: "photos"})
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	if !bytes.Equal(run("download", "photos/file.txt", "", nil, true), payload) {
		t.Fatal("payload")
	}
	a.Capacity++
	run("download", "photos/file.txt", "", nil, false)
}
