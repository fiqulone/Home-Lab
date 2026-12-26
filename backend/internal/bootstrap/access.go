package bootstrap

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"

	"homelabs/internal/httpapi"
	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/modules/storage"
	"homelabs/internal/platform/secrets"
	"homelabs/internal/platform/sqlite"
)

func accessSocket(store *sqlite.Store, queue *jobs.Service, state string) (net.Listener, http.Handler, error) {
	dir := os.Getenv("RUNTIME_DIRECTORY")
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || filepath.Base(dir) != "homelabs-access" {
		return nil, nil, errors.New("missing private access directory")
	}
	path := filepath.Join(dir, "access.sock")
	info, err := os.Lstat(dir)
	if err != nil || os.Geteuid() == 0 || info.Mode() != os.ModeDir|0750 ||
		int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() || int(info.Sys().(*syscall.Stat_t).Gid) != os.Getegid() {
		return nil, nil, errors.New("invalid access directory")
	}
	key, err := secrets.LoadTOTP()
	if err != nil {
		return nil, nil, err
	}
	if err := auth.NewFactors(key).CheckKeys(context.Background(), store, nil); err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(storage.RegistryDir); err == nil {
		if err := storage.Export(context.Background(), store, storage.RegistryDir); err != nil {
			log.Print("volume projection unavailable")
		}
	}
	if old, err := os.Lstat(path); err == nil && old.Mode()&os.ModeSocket != 0 {
		if active, err := net.Dial("unix", path); err == nil {
			active.Close()
			return nil, nil, errors.New("access socket already active")
		} else if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, nil, err
		}
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(path, 0660); err != nil {
		listener.Close()
		return nil, nil, err
	}
	return listener, httpapi.Access(sessions.New(store, auth.NewFactors(key)), queue, state), nil
}
