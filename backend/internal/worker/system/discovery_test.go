package system

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"homelabs/internal/modules/storage"
)

func TestInventory(t *testing.T) {
	rotating := true
	flash := false
	blocks := []block{
		{Name: "sda", Type: "disk", Tran: "usb", Rota: &rotating},
		{Name: "sda1", PKName: "sda", Type: "part", UUID: "ABCD-1234", FSType: "ext4", Number: "8:1", Size: 800},
		{Name: "sdb", Type: "disk", UUID: "abcdef12", FSType: "ext4", Rota: &flash, Size: 900, Number: "8:16"},
		{Name: "sdc", Type: "disk", Rota: &rotating, Number: "8:32"},
	}
	paths, err := mounts(strings.NewReader("42 12 8:1 / /mnt/test\\040disk ro,relatime - ext4 /dev/sda1 ro\n"))
	if err != nil {
		t.Fatal(err)
	}
	items := observations(blocks, paths)
	if len(items) != 4 || items[1].Kind != "USB" || items[1].Path != "/mnt/test disk" || items[2].Kind != "SSD" || !items[2].Eligible || items[3].Kind != "HDD" {
		t.Fatal("device classification")
	}
	inv := storage.Inventory{Items: items}
	a := storage.Approved{UUID: "abcd-1234", Path: "/mnt/test disk", Filesystem: "ext4", Capacity: 800}
	if inv.Reconcile(a).Status != "readonly" {
		t.Fatal("readonly mount")
	}
	blocks[1].Name = "sdd9"
	blocks[1].Number = "8:57"
	inv.Items = observations(blocks, map[string]mount{"8:57": {path: a.Path}})
	if inv.Reconcile(a).Status != "mounted" {
		t.Fatal("unstable id")
	}
	inv.Items = observations(append(blocks, blocks[1]), nil)
	if inv.Reconcile(a).Status != "conflict" || inv.Items[1].Eligible {
		t.Fatal("duplicate uuid")
	}
	inv.Items = nil
	if inv.Reconcile(a).Status != "missing" {
		t.Fatal("missing volume")
	}
	dir := t.TempDir()
	data, _ := json.Marshal([]storage.Approved{a})
	if err := os.WriteFile(filepath.Join(dir, "approved.json"), data, 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "approved.json"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := compare(&inv, dir); err != nil || inv.Results[a.UUID].Device.Status != "missing" {
		t.Fatal("registry comparison", err)
	}
}

func TestEventsAndTimer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	events := make(chan struct{}, 1)
	calls := 0
	run(ctx, events, func() error {
		calls++
		if calls == 3 {
			cancel()
		}
		return nil
	}, func() { events <- struct{}{} }, 50*time.Millisecond, time.Millisecond)
	if calls != 3 || ctx.Err() != context.Canceled {
		t.Fatal("initial, event and periodic scans expected")
	}
}

func TestHostInventory(t *testing.T) {
	if os.Getenv("HOMELABS_TEST_LSBLK") != "1" {
		t.Skip("explicit local read-only probe")
	}
	inv, err := Scan(t.Context())
	if err != nil || len(inv.Items) == 0 {
		t.Fatal("no disk found", err)
	}
	t.Logf("%d devices", len(inv.Items))
}

func TestBlockEvents(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan struct{}, 1)
	if err := watch(ctx, dir, events); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "b8:1")
	for _, change := range []func() error{
		func() error { return os.WriteFile(path, []byte("add"), 0600) },
		func() error { return os.WriteFile(path, []byte("change"), 0600) },
		func() error { return os.Remove(path) },
	} {
		if err := change(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-events:
		case <-time.After(time.Second):
			t.Fatal("missing block event")
		}
	}
}
