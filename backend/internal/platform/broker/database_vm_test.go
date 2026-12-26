package broker

import (
	"os"
	"testing"

	"homelabs/internal/modules/database"
)

func TestDatabaseVM(t *testing.T) {
	phase := os.Getenv("HOMELABS_VM_DATABASE")
	if phase != "create" && phase != "restart" {
		t.Skip("requires isolated database worker")
	}
	ctx := t.Context()
	list, err := Vaults(ctx, "")
	if err != nil || len(list) != 1 || list[0].ID != "demo" || list[0].Engine != "sqlite" {
		t.Fatal("registry", err)
	}
	run := func(action string, input database.Input, success bool) database.Result {
		t.Helper()
		out, err := Database(ctx, database.Request{ID: "demo", Target: list[0].Target, Action: action, Input: input})
		if (err == nil) != success {
			t.Fatalf("%s expected success=%t: %v", action, success, err)
		}
		return out
	}
	restore := database.Input{Name: "alpha", Confirm: "alpha", Destination: "beta"}
	if phase == "create" {
		base := database.Input{Name: "alpha", Confirm: "alpha"}
		run("create", base, true)
		run("create", base, false)
		row := database.Input{Name: "alpha", Confirm: "alpha", Key: "first", Value: "before", Backup: true}
		run("insert", row, true)
		run("backup", base, true)
		row.Key, row.Value = "second", "after"
		run("insert", row, true)
		run("restore", restore, true)
	}
	run("restore", restore, false)
	for name, count := range map[string]int{"alpha": 2, "beta": 1} {
		page := run("query", database.Input{Name: name, Object: "records"}, true)
		if len(page.Rows) != count || page.Rows[0]["v"] != "before" || count == 2 && page.Rows[1]["v"] != "after" {
			t.Fatal("unexpected contents", name)
		}
	}
	t.Log("SQLite source=2 restored=1 duplicate restore denied", phase)
}
