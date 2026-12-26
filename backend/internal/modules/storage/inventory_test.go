package storage

import "testing"

func TestMountObservation(t *testing.T) {
	a := Approved{UUID: "abcd", Path: "/mnt/homelabs/abcd", Filesystem: "ext4", Capacity: 100}
	item := Observation{Device: Device{UUID: a.UUID, Filesystem: a.Filesystem, Capacity: 100, Mounted: true}, Path: a.Path}
	inv := Inventory{Items: []Observation{item}}
	if inv.Reconcile(a).Status != "mounted" {
		t.Fatal("approved mount not found")
	}
	inv.Items[0].Path = "/srv/other"
	if inv.Reconcile(a).Status != "blocked" {
		t.Fatal("alternate path accepted")
	}
	inv.Items[0].Mounted = false
	if inv.Reconcile(a).Status != "unmounted" {
		t.Fatal("mount assumed")
	}
	inv.Items[0].Capacity++
	if inv.Reconcile(a).Status != "conflict" {
		t.Fatal("capacity change ignored")
	}
	for _, path := range []string{"/", "/mnt", "/media/../etc", "/srv/./other", "/mnt-2/drive", "/proc"} {
		if SafePath(path) {
			t.Fatal("unsafe path accepted")
		}
	}
}
