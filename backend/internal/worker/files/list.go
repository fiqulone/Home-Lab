package files

import (
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/unix"
	"homelabs/internal/modules/storage"
	"homelabs/internal/worker/recovery"
	"homelabs/internal/worker/system"
	"io"
	"os"
	"time"
)

func List(packet []byte) ([]byte, error) {
	var req storage.Listing
	if json.Unmarshal(packet, &req) != nil || !storage.ValidFolder(req.Folder) || !storage.UUID.MatchString(req.Volume.UUID) || !storage.SafePath(req.Volume.Path) {
		return nil, storage.ErrUnavailable
	}
	fd, err := volume(req.Volume, false)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	page, err := entries(fd, req.Folder)
	if err != nil {
		return nil, err
	}
	return json.Marshal(page)
}

func volume(a storage.Approved, write bool) (int, error) {
	if !storage.UUID.MatchString(a.UUID) || !storage.SafePath(a.Path) {
		return -1, storage.ErrUnavailable
	}
	if write && (a.Manager != "panel" || a.Filesystem != "ext4" || a.Path != "/mnt/homelabs/"+a.UUID) {
		return -1, storage.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	inv, err := system.Scan(ctx)
	d := inv.Reconcile(a)
	if err != nil || !d.Mounted || write && d.Status != "mounted" {
		return -1, storage.ErrUnavailable
	}
	item, _ := inv.Find(a.UUID)
	if write {
		state, e := recovery.Current(a.UUID)
		if e != nil || state.Status != "mounted" || state.Number != item.Number {
			return -1, storage.ErrUnavailable
		}
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, item.Path, &unix.OpenHow{Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return -1, err
	}
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || write && (st.Uid != 0 || st.Mode&0022 != 0) || fmt.Sprintf("%d:%d", unix.Major(st.Dev), unix.Minor(st.Dev)) != item.Number {
		unix.Close(fd)
		return -1, storage.ErrUnavailable
	}
	return fd, nil
}

func entries(base int, folder string) (storage.Page, error) {
	page := storage.Page{Items: []storage.Entry{}}
	if !storage.ValidFolder(folder) {
		return page, storage.ErrUnavailable
	}
	path := "HomeLabsFiles"
	if folder != "" {
		path += "/" + folder
	}
	const resolve = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV
	fd, err := unix.Openat2(base, path, &unix.OpenHow{Flags: unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: resolve})
	if err != nil {
		return page, err
	}
	defer unix.Close(fd)
	root, err := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		return page, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return page, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(129)
	if err != nil && err != io.EOF {
		return page, err
	}
	if len(names) > 128 {
		page.Truncated = true
		names = names[:128]
	}
	for _, name := range names {
		if !storage.ValidFolder(name) {
			continue
		}
		f, _, err := inspect(fd, name)
		if err != nil {
			continue
		}
		info, err := f.Stat()
		f.Close()
		if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		page.Items = append(page.Items, storage.Entry{Name: name, Directory: info.IsDir(), Size: info.Size(), Modified: info.ModTime().UTC()})
	}
	return page, nil
}
