package archive

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
	"homelabs/internal/modules/backup"
)

const mediaRoot = "/mnt/homelabs-archive"

func openMedia(path, media, source string) (*os.Root, error) {
	if !backup.ID.MatchString(media) {
		return nil, denied
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return nil, denied
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Uid != 0 {
		return nil, denied
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || parent.Sys().(*syscall.Stat_t).Dev == stat.Dev {
		return nil, denied
	}
	var fs unix.Statfs_t
	if unix.Statfs(path, &fs) != nil || fs.Type != unix.EXT4_SUPER_MAGIC && fs.Type != unix.XFS_SUPER_MAGIC {
		return nil, denied
	}
	if source != "" {
		src, e := os.Stat(source)
		if e != nil || src.Sys().(*syscall.Stat_t).Dev == stat.Dev {
			return nil, denied
		}
	}
	marker := filepath.Join(path, "media-id")
	m, e := os.Lstat(marker)
	if e != nil || !m.Mode().IsRegular() || m.Size() > 42 || m.Mode().Perm()&0022 != 0 || m.Sys().(*syscall.Stat_t).Uid != 0 {
		return nil, denied
	}
	id, e := os.ReadFile(marker)
	if e != nil || string(bytes.TrimSuffix(id, []byte{'\n'})) != media {
		return nil, denied
	}
	copies := filepath.Join(path, "copies")
	c, e := os.Lstat(copies)
	if e != nil || !c.IsDir() || c.Mode().Perm() != 0700 || c.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || c.Sys().(*syscall.Stat_t).Dev != stat.Dev {
		return nil, denied
	}
	root, e := os.OpenRoot(copies)
	if e != nil {
		return nil, denied
	}
	pinned, e := root.Stat(".")
	if e != nil || !os.SameFile(pinned, c) {
		root.Close()
		return nil, denied
	}
	return root, nil
}

func readCopy(root *os.Root, id string) ([]byte, error) {
	if !backup.RunID.MatchString(id) {
		return nil, denied
	}
	dir, err := root.Open(".")
	if err != nil {
		return nil, denied
	}
	defer dir.Close()
	fd, err := unix.Openat2(int(dir.Fd()), id+".age", &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_NONBLOCK | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
	if err != nil {
		return nil, denied
	}
	f := os.NewFile(uintptr(fd), id+".age")
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit+8192 || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, denied
	}
	return io.ReadAll(io.LimitReader(f, limit+8193))
}

func saveCopy(root *os.Root, id string, data []byte) error {
	if !backup.RunID.MatchString(id) || len(data) == 0 || len(data) > limit+8192 {
		return denied
	}
	tmp := "." + id + ".pending"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return denied
	}
	defer root.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil || root.Link(tmp, id+".age") != nil || root.Remove(tmp) != nil {
		return denied
	}
	dir, err := root.Open(".")
	if err != nil {
		return denied
	}
	defer dir.Close()
	if dir.Sync() != nil {
		return denied
	}
	stored, err := readCopy(root, id)
	if err != nil || !bytes.Equal(stored, data) {
		return denied
	}
	return nil
}
