package docker

import (
	"testing"
	"time"

	"homelabs/internal/worker/recovery"
)

func TestDependencies(t *testing.T) {
	ids := []string{"a", "b"}
	mounts := map[string]recovery.State{"a": {Status: "mounted", MountID: "1", Number: "8:1"}, "b": {Status: "mounted", MountID: "2", Number: "8:2"}}
	report := recovery.Result{At: time.Now(), Volumes: mounts}
	read := func(id string) (recovery.State, error) { return mounts[id], nil }
	key := signature(ids, report, read)
	if key == "" {
		t.Fatal("valid mounts rejected")
	}
	c := Container{ID: "kit", Status: "created", Restart: "no", Label: "managed", Mounts: []struct{ Type, Source string }{{"bind", recovery.Base + "/a"}, {"bind", recovery.Base + "/b"}}}
	if action(c, "kit", ids, "", key) != "start" {
		t.Fatal("start not requested")
	}
	c.Status, c.Running = "running", true
	if action(c, "kit", ids, "old", key) != "restart" || action(c, "kit", ids, key, key) != "" {
		t.Fatal("non-idempotent restart")
	}
	c.Mounts[1].Source = "/"
	if action(c, "kit", ids, "", key) != "" {
		t.Fatal("unapproved bind accepted")
	}
	delete(mounts, "b")
	if signature(ids, report, read) != "" {
		t.Fatal("missing dependency accepted")
	}
	report.At = time.Now().Add(-time.Minute)
	if signature(ids[:1], report, read) != "" {
		t.Fatal("stale inventory accepted")
	}
}
