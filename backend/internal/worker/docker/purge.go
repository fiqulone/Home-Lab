package docker

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func purgeScope(dir string) error {
	var parent unix.Statx_t
	if unix.Statx(unix.AT_FDCWD, filepath.Dir(dir), unix.AT_SYMLINK_NOFOLLOW, unix.STATX_MNT_ID, &parent) != nil || parent.Mask&unix.STATX_MNT_ID == 0 {
		return denied
	}
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() && !entry.Type().IsRegular() {
			return denied
		}
		if filepath.Dir(path) == dir && entry.Name() != "data" && entry.Name() != "active.json" {
			return denied
		}
		var info unix.Statx_t
		if unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_MNT_ID, &info) != nil || info.Mnt_id != parent.Mnt_id {
			return denied
		}
		return nil
	})
}

func purgeStopped(ctx context.Context, dir string, r record) error {
	name := r.Draft.Name
	network := "hl-" + name
	if dir != filepath.Join(base, name) || purgeScope(dir) != nil {
		return denied
	}
	out, err := command(ctx, "network", "inspect", "--format", `{{.Internal}} {{index .Labels "homelabs.app"}} {{len .Containers}}`, network)
	if err != nil || strings.TrimSpace(string(out)) != "true "+name+" 0" || status(ctx, r) != "stopped" {
		return denied
	}
	if _, err = command(ctx, "rm", "-v", r.ID); err != nil {
		return err
	}
	if _, err = command(ctx, "network", "rm", network); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}
