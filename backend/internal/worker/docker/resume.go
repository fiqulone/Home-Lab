package docker

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"homelabs/internal/worker/recovery"
)

type Container struct {
	ID         string
	Running    bool
	Status     string
	Label      string
	Restart    string
	Privileged bool
	Devices    int
	PIDMode    string
	Network    string
	Mounts     []struct{ Type, Source string }
}

const inspect = `{"ID":{{json .Id}},"Running":{{json .State.Running}},"Status":{{json .State.Status}},
"Label":{{json (index .Config.Labels "homelabs.recovery")}},"Restart":{{json .HostConfig.RestartPolicy.Name}},
"Privileged":{{json .HostConfig.Privileged}},"Devices":{{len .HostConfig.Devices}},
"PIDMode":{{json .HostConfig.PidMode}},"Network":{{json .HostConfig.NetworkMode}},"Mounts":{{json .Mounts}}}`

func command(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/docker", append([]string{"--host", "unix:///run/docker.sock", "--config", "/etc/homelabs/docker-empty"}, args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent"}
	return cmd.Output()
}

func signature(ids []string, report recovery.Result, current func(string) (recovery.State, error)) string {
	if len(ids) == 0 || time.Since(report.At) < 0 || time.Since(report.At) > time.Minute {
		return ""
	}
	var parts []string
	for _, id := range ids {
		want := report.Volumes[id]
		got, err := current(id)
		if err != nil || want.Status != "mounted" || want.MountID == "" || got != want {
			return ""
		}
		parts = append(parts, id+":"+got.MountID+":"+got.Number)
	}
	return strings.Join(parts, ",")
}

func action(c Container, id string, required []string, previous, next string) string {
	if next == "" || id != c.ID || c.Label != "managed" || c.Restart != "no" {
		return ""
	}
	if c.Privileged || c.Devices != 0 || c.PIDMode == "host" || c.Network == "host" {
		return ""
	}
	paths := map[string]bool{}
	for _, v := range required {
		paths[recovery.Base+"/"+v] = false
	}
	for _, m := range c.Mounts {
		if m.Type != "bind" {
			continue
		}
		if _, ok := paths[m.Source]; !ok {
			return ""
		}
		paths[m.Source] = true
	}
	for _, found := range paths {
		if !found {
			return ""
		}
	}
	if c.Status == "created" || c.Status == "exited" {
		return "start"
	}
	if c.Status == "running" && c.Running && previous != next {
		return "restart"
	}
	return ""
}

func Resume(ctx context.Context, p recovery.Policy) error {
	var report recovery.Result
	if err := recovery.Load(recovery.Report, 0, &report); err != nil {
		return err
	}
	var failures error
	for id, required := range p.Containers {
		path := "/run/homelabs-resume/" + id
		key := signature(required, report, recovery.Current)
		if key == "" {
			os.Remove(path)
			if err := recovery.Audit("wait", id, "volume_unavailable"); err != nil {
				return err
			}
			continue
		}
		var previous string
		if err := recovery.Load(path, os.Geteuid(), &previous); err != nil && !os.IsNotExist(err) {
			return err
		}
		data, err := command(ctx, "inspect", "--type", "container", "--format", inspect, id)
		var c Container
		if err != nil || len(data) > 65536 || json.Unmarshal(data, &c) != nil {
			failures = errors.New("container inspection failed")
			continue
		}
		op := action(c, id, required, previous, key)
		if op == "" {
			continue
		}
		if signature(required, report, recovery.Current) != key {
			continue
		}
		if err := recovery.Audit(op, id, "attempt"); err != nil {
			return err
		}
		if _, err := command(ctx, op, id); err != nil {
			recovery.Audit(op, id, "failed")
			failures = errors.New("container operation failed")
			continue
		}
		if err := recovery.Save(path, key); err != nil {
			return err
		}
		if err := recovery.Audit(op, id, "success"); err != nil {
			return err
		}
	}
	return failures
}
