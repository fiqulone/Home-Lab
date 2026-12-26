package terminal

import (
	"context"

	"homelabs/internal/modules/applications"
)

type Target struct {
	Name     string `json:"name"`
	Revision string `json:"revision"`
	Running  bool   `json:"running"`
	Path     string `json:"path"`
}

func Inventory(ctx context.Context) ([]Target, error) {
	list, err := applications.Exchange(ctx, applications.Operation{Action: "list"}, nil)
	if err != nil {
		return nil, err
	}
	return targets(list), nil
}

func targets(list []applications.Installed) []Target {
	out := []Target{}
	for _, item := range list {
		d := item.Draft
		if !applications.ValidName(d.Name) || d.Image != "docker.io/library/adminer" || len(d.Mounts) != 0 || len(d.Secrets) != 0 || len(item.Revision) != 26 || item.Status != "online" && item.Status != "stopped" {
			continue
		}
		out = append(out, Target{Name: d.Name, Revision: item.Revision, Running: item.Status == "online", Path: "/data"})
	}
	return out
}
