package applications

import (
	"encoding/json"
	"testing"
)

func TestDraft(t *testing.T) {
	var items []struct{ ID, Image, Digest string }
	if err := json.Unmarshal(Catalog(), &items); err != nil {
		t.Fatal(err)
	}
	var valid Draft
	for _, item := range items {
		if item.ID == "postgresql" {
			valid = Draft{Name: "demo", Template: item.ID, Image: item.Image, Digest: item.Digest, CPU: 500, Memory: 512}
		}
	}
	allowed := func(id string) bool { return id == "aaaa" }
	for _, id := range []string{"postgresql", ""} {
		d := valid
		d.Template = id
		d.Secrets = []Secret{{"POSTGRES_PASSWORD", "secret:database"}}
		d.Ports = []Port{{15432, 5432}}
		d.Mounts = []Mount{{"aaaa", "/data"}}
		if v := d.Validate(allowed); !v.Valid || v.Deployable {
			t.Fatal(v)
		}
	}
	for _, mutate := range []func(*Draft){
		func(d *Draft) { d.Name = "../root" },
		func(d *Draft) { d.Digest = "latest" },
		func(d *Draft) { d.Template = "qucloud" },
		func(d *Draft) { d.Image = "other.example/demo" },
		func(d *Draft) { d.Ports = []Port{{5432, 5432}, {5432, 80}} },
		func(d *Draft) { d.Mounts = []Mount{{"aaaa", "/var/run/docker.sock"}} },
		func(d *Draft) { d.Mounts = []Mount{{"bbbb", "/data"}} },
		func(d *Draft) { d.Secrets = []Secret{{"DB_PASSWORD", "plain"}} },
		func(d *Draft) { d.CPU = 0 },
	} {
		d := valid
		mutate(&d)
		if d.Validate(allowed).Valid {
			t.Fatal("invalid draft accepted")
		}
	}
}
