package docker

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"homelabs/internal/modules/applications"
)

func TestDeployDirectory(t *testing.T) {
	root := t.TempDir()
	if _, err := directory(root, "../escape"); err == nil {
		t.Fatal("traversal")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := directory(root, "link"); err == nil {
		t.Fatal("symlink")
	}
	dir, err := directory(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "data", "keep")
	if err = os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = directory(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "keep" {
		t.Fatal("data lost")
	}
	if purgeScope(dir) != nil {
		t.Fatal("private data rejected")
	}
	if err = os.Symlink(root, filepath.Join(dir, "data", "outside")); err != nil || purgeScope(dir) == nil {
		t.Fatal("unsafe purge scope")
	}
}

func TestDeployProfile(t *testing.T) {
	var items []struct{ ID, Image, Digest string }
	if err := json.Unmarshal(applications.Catalog(), &items); err != nil {
		t.Fatal(err)
	}
	var d applications.Draft
	for _, item := range items {
		if item.ID == "adminer" {
			d = applications.Draft{Name: "demo", Image: item.Image, Digest: item.Digest, CPU: 500, Memory: 512, Ports: []applications.Port{{Host: 18080, Container: 8080}}}
		}
	}
	op := applications.Operation{Action: "install", Draft: d}
	if !op.Valid() {
		t.Fatal("profile rejected")
	}
	purge := applications.Operation{Action: "purge", Revision: rand.Text(), Draft: d}
	if purge.Valid() {
		t.Fatal("missing confirmation")
	}
	purge.Confirm = d.Name
	if !purge.Valid() {
		t.Fatal("confirmed purge rejected")
	}
	args := strings.Join(createArgs(base+"/demo", record{Installed: applications.Installed{Draft: d, Revision: rand.Text()}}), " ")
	for _, s := range []string{"--user 33:33", "--cap-drop ALL", "no-new-privileges", "--read-only", "--publish 127.0.0.1:18080:8080/tcp", "src=/Panel/HOME/aplikasi/demo/data,dst=/data,readonly", d.Image + "@" + d.Digest} {
		if !strings.Contains(args, s) {
			t.Fatal(s)
		}
	}
	for _, change := range []func(*applications.Operation){
		func(o *applications.Operation) { o.Action = "exec" },
		func(o *applications.Operation) { o.Draft.Image = "docker.io/other/adminer" },
		func(o *applications.Operation) { o.Draft.Digest = "latest" },
		func(o *applications.Operation) {
			o.Draft.Mounts = []applications.Mount{{Volume: "/var/run/docker.sock", Target: "/data"}}
		},
		func(o *applications.Operation) { o.Draft.Name = "../root" },
		func(o *applications.Operation) {
			o.Draft.Secrets = []applications.Secret{{Env: "DB_PASSWORD", Ref: "secret:database"}}
		},
	} {
		invalid := op
		change(&invalid)
		if invalid.Valid() {
			t.Fatal("unsafe deployment")
		}
	}
}

func guestRegistry(t *testing.T) string {
	t.Helper()
	binary, err := os.ReadFile("/bin/busybox")
	if err != nil {
		t.Fatal(err)
	}
	var layer, packed bytes.Buffer
	tw := tar.NewWriter(&layer)
	if err = tw.WriteHeader(&tar.Header{Name: "bin/busybox", Mode: 0755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	tw.Write(binary)
	for _, name := range []string{"stty", "timeout"} {
		if err = tw.WriteHeader(&tar.Header{Name: "bin/" + name, Typeflag: tar.TypeSymlink, Linkname: "busybox", Mode: 0777}); err != nil {
			t.Fatal(err)
		}
	}
	if err = tw.WriteHeader(&tar.Header{Name: "data/", Typeflag: tar.TypeDir, Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	if err = tw.WriteHeader(&tar.Header{Name: "bin/sh", Typeflag: tar.TypeSymlink, Linkname: "busybox", Mode: 0777}); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz := gzip.NewWriter(&packed)
	gz.Write(layer.Bytes())
	gz.Close()
	digest := func(b []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }
	config := []byte(fmt.Sprintf(`{"architecture":"amd64","os":"linux","config":{},"rootfs":{"type":"layers","diff_ids":[%q]}}`, digest(layer.Bytes())))
	blobs := map[string][]byte{}
	descriptor := func(kind string, b []byte) map[string]any {
		blobs[digest(b)] = b
		return map[string]any{"mediaType": "application/vnd.docker." + kind, "size": len(b), "digest": digest(b)}
	}
	const media = "application/vnd.docker.distribution.manifest.v2+json"
	manifest, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": media, "config": descriptor("container.image.v1+json", config), "layers": []any{descriptor("image.rootfs.diff.tar.gzip", packed.Bytes())}})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Docker-Distribution-Api-Version", "registry/2.0")
		switch r.URL.Path {
		case "/v2/":
			w.Write([]byte("{}"))
		case "/v2/demo/manifests/" + digest(manifest):
			w.Header().Set("Content-Type", media)
			w.Header().Set("Docker-Content-Digest", digest(manifest))
			w.Write(manifest)
		default:
			b, ok := blobs[strings.TrimPrefix(r.URL.Path, "/v2/demo/blobs/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(b)))
			w.Write(b)
		}
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://") + "/demo@" + digest(manifest)
}

func TestGuestDeploy(t *testing.T) {
	if os.Getenv("HL_GUEST_TEST") != "deploy" {
		t.Skip("isolated VM only")
	}
	ctx := t.Context()
	image := guestRegistry(t)
	if err := pull(ctx, strings.Split(image, "@")[0]+"@sha256:"+strings.Repeat("0", 64)); err == nil {
		t.Fatal("unknown digest accepted")
	}
	if err := pull(ctx, image); err != nil {
		t.Fatal("pull", err)
	}
	t.Log("pull and digest verified")
	dir, err := directory(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	var old record
	for i := range 3 {
		next := record{Installed: applications.Installed{Revision: rand.Text(), Draft: applications.Draft{Name: "demo", Ports: []applications.Port{{Host: 16544, Container: 8080}}}}}
		prior := "stopped"
		if i > 0 {
			prior = "online"
		}
		args := []string{"create", "--label", "homelabs.revision=" + next.Revision, "--network", "none", "--user", "33:33", "--cap-drop", "ALL", "--read-only", "--security-opt", "no-new-privileges", "--health-cmd", "/bin/busybox true", "--health-interval", "1s", "--stop-timeout", "1", image, "/bin/busybox", "sleep", "300"}
		if i == 1 {
			args[len(args)-2] = "false"
			args = args[:len(args)-1]
		} else {
			args = append(args[:len(args)-3], "/bin/sh", "-c", "echo 'Warning: private-fixture' >&2; exec /bin/busybox sleep 300")
		}
		err = replace(ctx, dir, old, next, prior, args, func(n int) error { t.Log("checkpoint", n); return nil })
		if i == 1 {
			if err == nil || healthy(ctx, old) != nil {
				t.Fatal("rollback failed", err)
			}
			t.Log("rollback verified")
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "active.json"))
		if err != nil || json.Unmarshal(b, &old) != nil || old.Revision != next.Revision || status(ctx, old) != "online" {
			t.Fatal("commit failed", err)
		}
	}
	info, err := runtimeInfo(ctx, old)
	if err != nil || info.State != "running" || info.CPU == "" || info.Memory == "" {
		t.Fatal("runtime stats", info, err)
	}
	if lines, err := readLogs(ctx, old.ID); err != nil || len(lines) != 1 || !strings.HasSuffix(lines[0], " · Peringatan") {
		t.Fatal("logs", err)
	}
	t.Log("runtime stats and logs verified")
	console, err := startPTY(ctx, old.ID)
	if err != nil {
		t.Fatal("PTY startup", err)
	}
	for _, op := range []string{"pwd", "uid", "tty", "size 32 96", "size 24 80"} {
		if !console.run(op) {
			console.close()
			t.Fatal("PTY", op)
		}
	}
	if console.run("host") || !console.close() {
		t.Fatal("PTY shutdown")
	}
	t.Log("non-root PTY, resize and shutdown verified")
	for _, action := range []string{"restart", "stop", "start"} {
		if _, err = command(ctx, action, old.ID); err != nil {
			t.Fatal(err)
		}
		if action == "stop" && status(ctx, old) != "stopped" || action != "stop" && healthy(ctx, old) != nil {
			t.Fatal(action)
		}
	}
	if err = removeStopped(ctx, dir, old); err == nil {
		t.Fatal("removed running container")
	}
	if _, err = command(ctx, "stop", old.ID); err != nil {
		t.Fatal(err)
	}
	if err = removeStopped(ctx, dir, old); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "data")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "active.json")); !os.IsNotExist(err) {
		t.Fatal("stale manifest")
	}
	dir, err = directory(base, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = command(ctx, "network", "create", "--internal", "--label", "homelabs.app=demo", "hl-demo"); err != nil {
		t.Fatal(err)
	}
	id, err := command(ctx, "create", "--network", "hl-demo", "--label", "homelabs.revision="+old.Revision, image, "/bin/busybox", "true")
	if err != nil {
		t.Fatal(err)
	}
	old.ID = strings.TrimSpace(string(id))
	if save(dir, old) != nil || os.WriteFile(filepath.Join(dir, "data", "demo"), []byte("test"), 0600) != nil {
		t.Fatal("fixture")
	}
	if err = purgeStopped(ctx, dir, old); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("app data remains")
	}
	if _, err = command(ctx, "network", "inspect", "hl-demo"); err == nil {
		t.Fatal("network remains")
	}
	t.Log("permanent removal verified")
}

func TestFilteredLogs(t *testing.T) {
	line := "2026-12-26T10:45:10.123Z Warning: token=secret password=hidden\n"
	logs := filteredLogs(strings.Repeat(line, 60))
	if len(logs) != 50 || logs[0] != "2026-12-26T10:45:10Z · Peringatan" {
		t.Fatal("unsafe logs")
	}
	var out boundedLog
	if _, err := out.Write(make([]byte, 65537)); err == nil {
		t.Fatal("oversized logs")
	}
}
