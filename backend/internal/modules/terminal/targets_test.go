package terminal

import (
	"homelabs/internal/modules/applications"
	"strings"
	"testing"
)

func TestManagedTargets(t *testing.T) {
	item := applications.Installed{Draft: applications.Draft{Name: "demo", Image: "docker.io/library/adminer"}, Status: "online", Revision: strings.Repeat("A", 26)}
	stopped, unknown, invalid, foreign := item, item, item, item
	stopped.Draft.Name, stopped.Status = "other", "stopped"
	unknown.Status = "unknown"
	invalid.Draft.Name = "../host"
	foreign.Draft.Image = "external"
	list := targets([]applications.Installed{item, stopped, unknown, invalid, foreign})
	if len(list) != 2 || list[0].Path != "/data" || !list[0].Running || list[1].Running {
		t.Fatal(list)
	}
}
