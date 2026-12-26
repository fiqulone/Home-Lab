package docker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"homelabs/internal/modules/applications"
	"homelabs/internal/modules/home"
)

const base = "/Panel/HOME/aplikasi"

var denied = errors.New("deployment denied")

type record struct {
	applications.Installed
	ID string
}
type approval struct {
	URL          string
	Name, Digest string
	Port         int
	Until        time.Time
	Reviewed     bool
}

func privateDir(path string, uid int) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || int(info.Sys().(*syscall.Stat_t).Uid) != uid || info.Mode().Perm()&0022 != 0 {
		return denied
	}
	return nil
}

func directory(root, name string) (string, error) {
	if !applications.ValidName(name) || privateDir(root, os.Geteuid()) != nil {
		return "", denied
	}
	dir := filepath.Join(root, name)
	for _, path := range []string{dir, filepath.Join(dir, "data")} {
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		if privateDir(path, os.Geteuid()) != nil {
			return "", denied
		}
	}
	return dir, nil
}

func approvalFor(d applications.Draft) (approval, bool) {
	const path = "/etc/homelabs/deploy.json"
	if privateDir("/etc/homelabs", 0) != nil {
		return approval{}, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode().Perm()&0022 != 0 || info.Size() > 65536 {
		return approval{}, false
	}
	raw, err := os.ReadFile(path)
	var rules []approval
	if err != nil || json.Unmarshal(raw, &rules) != nil {
		return approval{}, false
	}
	for _, r := range rules {
		if r.Reviewed && r.Name == d.Name && r.Digest == d.Digest && r.Port == d.Ports[0].Host && time.Now().Before(r.Until) {
			return r, true
		}
	}
	return approval{}, false
}

func approved(d applications.Draft) bool {
	_, ok := approvalFor(d)
	return ok
}

func load(dir string) (record, error) {
	var r record
	b, err := os.ReadFile(filepath.Join(dir, "active.json"))
	if err != nil {
		return r, err
	}
	if json.Unmarshal(b, &r) != nil || r.Draft.Name != filepath.Base(dir) || !regexpID.MatchString(r.ID) || !(applications.Operation{Action: "install", Draft: r.Draft}).Valid() {
		return record{}, denied
	}
	return r, nil
}

func save(dir string, r record) error {
	f, err := os.CreateTemp(dir, ".active-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(r)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "active.json"))
}

func status(ctx context.Context, r record) string {
	raw, err := command(ctx, "inspect", "--type=container", "--format", `{{index .Config.Labels "homelabs.revision"}} {{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}`, r.ID)
	fields := strings.Fields(string(raw))
	if err != nil || len(fields) < 2 || fields[0] != r.Revision {
		return "unknown"
	}
	if fields[1] == "exited" || fields[1] == "created" {
		return "stopped"
	}
	if fields[1] == "running" && len(fields) == 3 && fields[2] == "healthy" {
		return "online"
	}
	return "unhealthy"
}

func healthy(ctx context.Context, r record) error {
	for range 30 {
		switch status(ctx, r) {
		case "online":
			return nil
		case "stopped":
			return denied
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return denied
}

func inventoryApps(ctx context.Context) ([]applications.Installed, error) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	items := []applications.Installed{}
	for _, entry := range entries {
		if !entry.IsDir() || !applications.ValidName(entry.Name()) {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		if privateDir(dir, os.Geteuid()) != nil {
			return nil, denied
		}
		r, err := load(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		r.Status = status(ctx, r)
		r.URL = ""
		if rule, ok := approvalFor(r.Draft); ok && r.Status == "online" && home.SafeURL(rule.URL) {
			r.URL = rule.URL
		}
		items = append(items, r.Installed)
	}
	return items, ctx.Err()
}

func pull(ctx context.Context, image string) error {
	if _, err := command(ctx, "pull", image); err != nil {
		return err
	}
	b, err := command(ctx, "image", "inspect", "--format", `{{json .RepoDigests}}`, image)
	var refs []string
	if err != nil || json.Unmarshal(b, &refs) != nil {
		return denied
	}
	for _, ref := range refs {
		if ref == image || ref == strings.TrimPrefix(image, "docker.io/library/") || ref == strings.TrimPrefix(image, "docker.io/") {
			return nil
		}
	}
	return denied
}

func verify(ctx context.Context, image string) error {
	db, err := os.Stat("/var/cache/homelabs-trivy/db/trivy.db")
	if err != nil || !db.Mode().IsRegular() || time.Since(db.ModTime()) < 0 || time.Since(db.ModTime()) > 48*time.Hour {
		return denied
	}
	if err := pull(ctx, image); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/trivy", "image", "--image-src", "docker", "--scanners", "vuln", "--severity", "HIGH,CRITICAL", "--exit-code", "1", "--skip-db-update", "--offline-scan", "--cache-dir", "/var/cache/homelabs-trivy", image)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent", "DOCKER_HOST=unix:///run/docker.sock"}
	return cmd.Run()
}

func createArgs(dir string, r record) []string {
	d := r.Draft
	return []string{"create", "--name", "hl-" + d.Name + "-" + r.Revision, "--label", "homelabs.revision=" + r.Revision,
		"--user", "33:33", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,nodev,size=32m,mode=1777",
		"--pids-limit", "128", "--restart", "no", "--memory", strconv.Itoa(d.Memory) + "m", "--cpus", fmt.Sprintf("%.3f", float64(d.CPU)/1000),
		"--network", "hl-" + d.Name, "--publish", fmt.Sprintf("127.0.0.1:%d:8080/tcp", d.Ports[0].Host),
		"--mount", "type=bind,src=" + dir + "/data,dst=/data,readonly,bind-recursive=disabled",
		"--health-cmd", `php -r 'exit(@file_get_contents("http://127.0.0.1:8080/")===false?1:0);'`, "--health-interval", "3s", "--health-timeout", "2s", "--health-retries", "3", d.Image + "@" + d.Digest}
}

func free(ctx context.Context, d applications.Draft, old, next string) error {
	var b bytes.Buffer
	var ports []int
	if inspectPorts(ctx, &b, old, next) != nil || json.Unmarshal(b.Bytes(), &ports) != nil || slices.Contains(ports, d.Ports[0].Host) {
		return denied
	}
	return applications.RecheckBindings(d.Ports)
}

func deploy(ctx context.Context, op applications.Operation, step func(int) error) error {
	if !op.Valid() {
		return denied
	}
	d := op.Draft
	if op.Action != "stop" && op.Action != "remove" && op.Action != "purge" && !approved(d) {
		return denied
	}
	if op.Action != "install" && privateDir(filepath.Join(base, d.Name), os.Geteuid()) != nil {
		return denied
	}
	if op.Action == "install" && free(ctx, d, "", "") != nil {
		return denied
	}
	dir, err := directory(base, d.Name)
	if err != nil {
		return err
	}
	old, err := load(dir)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if exists != (op.Action != "install") || old.Revision != op.Revision {
		return denied
	}
	prior := "stopped"
	if exists {
		prior = status(ctx, old)
		if prior == "unknown" {
			return denied
		}
	}
	if err = step(10); err != nil {
		return err
	}
	switch op.Action {
	case "remove", "purge":
		if prior != "stopped" || !reflect.DeepEqual(old.Draft, d) {
			return denied
		}
		if op.Action == "purge" {
			return purgeStopped(ctx, dir, old)
		}
		return removeStopped(ctx, dir, old)
	case "start", "restart", "stop":
		if !reflect.DeepEqual(old.Draft, d) {
			return denied
		}
		if op.Action != "stop" && prior == "stopped" && free(ctx, d, old.ID, "") != nil {
			return denied
		}
		if _, err = command(ctx, op.Action, old.ID); err != nil {
			return err
		}
		if op.Action == "stop" {
			if status(ctx, old) != "stopped" {
				return denied
			}
			return nil
		}
		return healthy(ctx, old)
	case "rollback":
		if old.Previous == nil || !reflect.DeepEqual(*old.Previous, d) {
			return denied
		}
	}
	if err = verify(ctx, d.Image+"@"+d.Digest); err != nil {
		return err
	}
	if err = step(45); err != nil {
		return err
	}
	network := "hl-" + d.Name
	if _, err = command(ctx, "network", "inspect", network); err != nil {
		if _, err = command(ctx, "network", "create", "--internal", "--label", "homelabs.app="+d.Name, network); err != nil {
			return err
		}
	}
	b, err := command(ctx, "network", "inspect", "--format", `{{.Internal}} {{index .Labels "homelabs.app"}}`, network)
	if err != nil || strings.TrimSpace(string(b)) != "true "+d.Name || !approved(d) {
		return denied
	}
	next := record{Installed: applications.Installed{Draft: d, Revision: rand.Text()}}
	if exists {
		next.Previous = &old.Draft
	}
	return replace(ctx, dir, old, next, prior, createArgs(dir, next), step)
}

func replace(ctx context.Context, dir string, old, next record, prior string, args []string, step func(int) error) error {
	d := next.Draft
	b, err := command(ctx, args...)
	next.ID = strings.TrimSpace(string(b))
	if err != nil || !regexpID.MatchString(next.ID) {
		return denied
	}
	committed, restore := false, false
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if committed {
			if old.ID != "" {
				command(clean, "rm", old.ID)
			}
			return
		}
		command(clean, "rm", "-f", next.ID)
		if restore {
			command(clean, "start", old.ID)
		}
	}()
	if err = step(65); err != nil {
		return err
	}
	if prior != "stopped" {
		restore = true
		if _, err = command(ctx, "stop", old.ID); err != nil {
			return err
		}
	}
	if err = free(ctx, d, old.ID, next.ID); err != nil {
		return err
	}
	if _, err = command(ctx, "start", next.ID); err != nil {
		return err
	}
	if err = step(80); err != nil {
		return err
	}
	if err = healthy(ctx, next); err != nil {
		return err
	}
	if err = step(95); err != nil {
		return err
	}
	if err = save(dir, next); err != nil {
		return err
	}
	committed = true
	return nil
}

func ServeDeploy(ctx context.Context, in io.Reader, out io.Writer) error {
	if privateDir("/Panel", 0) != nil || privateDir("/Panel/HOME", 0) != nil || privateDir(base, os.Geteuid()) != nil {
		return denied
	}
	var op applications.Operation
	dec := json.NewDecoder(io.LimitReader(in, 8192))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&op); err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if op.Action == "inspect" || op.Action == "logs" {
		read, cancel := context.WithTimeout(ctx, 7*time.Second)
		defer cancel()
		item, err := containerInfo(read, op.Draft.Name, op.Action)
		if err != nil {
			return err
		}
		return enc.Encode(applications.Report{Progress: 100, Items: []applications.Installed{item}})
	}
	if op.Action == "list" {
		items, err := inventoryApps(ctx)
		if err != nil {
			return err
		}
		return enc.Encode(applications.Report{Progress: 100, Items: items})
	}
	lock, err := os.Open(base)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	if err = deploy(ctx, op, func(n int) error { return enc.Encode(applications.Report{Progress: n}) }); err != nil {
		return err
	}
	return enc.Encode(applications.Report{Progress: 100})
}
