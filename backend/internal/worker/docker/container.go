package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"homelabs/internal/modules/applications"
)

type boundedLog struct{ data bytes.Buffer }

func removeStopped(ctx context.Context, dir string, r record) error {
	if status(ctx, r) != "stopped" {
		return denied
	}
	if _, err := command(ctx, "rm", r.ID); err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, "active.json"))
}

func (b *boundedLog) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > 65536 {
		return 0, denied
	}
	return b.data.Write(p)
}

func filteredLogs(raw string) []string {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) > 50 {
		lines = lines[len(lines)-50:]
	}
	result := []string{}
	for _, line := range lines {
		stamp, text, _ := strings.Cut(line, " ")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			continue
		}
		kind := "Pesan aplikasi disaring"
		switch {
		case strings.Contains(text, "Fatal error"):
			kind = "Kesalahan fatal"
		case strings.Contains(text, "Warning"):
			kind = "Peringatan"
		case strings.Contains(text, "Accepted"):
			kind = "Koneksi diterima"
		case strings.Contains(text, "Closing"):
			kind = "Koneksi ditutup"
		case strings.Contains(text, "Development Server") && strings.Contains(text, "started"):
			kind = "Server dimulai"
		case strings.Contains(text, "[200]"):
			kind = "HTTP 200"
		case strings.Contains(text, "[404]"):
			kind = "HTTP 404"
		case strings.Contains(text, "[500]"):
			kind = "HTTP 500"
		}
		result = append(result, at.UTC().Format(time.RFC3339)+" · "+kind)
	}
	return result
}

func readLogs(ctx context.Context, id string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/docker", "--host", "unix:///run/docker.sock", "--config", "/etc/homelabs/docker-empty", "logs", "--timestamps", "--tail", "50", id)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent"}
	var output boundedLog
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return filteredLogs(output.data.String()), nil
}

func runtimeInfo(ctx context.Context, r record) (*applications.Runtime, error) {
	var info applications.Runtime
	raw, err := command(ctx, "inspect", "--type=container", "--format", `{"state":{{json .State.Status}},"started":{{json .State.StartedAt}},"restarts":{{.RestartCount}}}`, r.ID)
	if err != nil || json.Unmarshal(raw, &info) != nil {
		return nil, denied
	}
	if info.State == "running" {
		raw, err = command(ctx, "stats", "--no-stream", "--format", `{"cpu":{{json .CPUPerc}},"memory":{{json .MemUsage}},"network":{{json .NetIO}},"pids":{{json .PIDs}}}`, r.ID)
		if err == nil {
			var stats applications.Runtime
			if json.Unmarshal(raw, &stats) == nil {
				info.CPU, info.Memory, info.Network, info.PIDs = stats.CPU, stats.Memory, stats.Network, stats.PIDs
			}
		}
	}
	return &info, nil
}

func containerInfo(ctx context.Context, name, action string) (applications.Installed, error) {
	dir := filepath.Join(base, name)
	if !applications.ValidName(name) || privateDir(dir, os.Geteuid()) != nil {
		return applications.Installed{}, denied
	}
	r, err := load(dir)
	if err != nil {
		return applications.Installed{}, err
	}
	r.Status = status(ctx, r)
	if r.Status == "unknown" {
		return applications.Installed{}, denied
	}
	r.Previous = nil
	if action == "logs" {
		r.Logs, err = readLogs(ctx, r.ID)
	} else {
		r.Runtime, err = runtimeInfo(ctx, r)
	}
	return r.Installed, err
}
