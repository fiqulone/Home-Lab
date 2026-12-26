package files

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
	"homelabs/internal/modules/storage"
)

const safeResolve = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV
const quota = 64 << 20
const maxItems = 4096

func open(base int, name string, flags uint64) (*os.File, error) {
	fd, err := unix.Openat2(base, name, &unix.OpenHow{Flags: flags | unix.O_CLOEXEC, Resolve: safeResolve})
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func private(f *os.File) bool {
	var s unix.Stat_t
	return unix.Fstat(int(f.Fd()), &s) == nil && int(s.Uid) == os.Geteuid() && s.Mode&0022 == 0
}

func inspect(base int, name string) (*os.File, unix.Stat_t, error) {
	var s unix.Stat_t
	f, err := open(base, name, unix.O_PATH)
	if err != nil {
		return nil, s, err
	}
	if unix.Fstat(int(f.Fd()), &s) != nil || !(s.Mode&unix.S_IFMT == unix.S_IFDIR || s.Mode&unix.S_IFMT == unix.S_IFREG && s.Nlink == 1) {
		f.Close()
		return nil, s, storage.ErrUnavailable
	}
	return f, s, nil
}

func readFile(base int, name string) ([]byte, error) {
	f, s, err := inspect(base, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if s.Mode&unix.S_IFMT != unix.S_IFREG || s.Size > storage.Limit {
		return nil, storage.ErrUnavailable
	}
	src, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
	if err != nil {
		return nil, err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, storage.Limit+1))
	if err != nil || int64(len(data)) != s.Size {
		return nil, storage.ErrUnavailable
	}
	return data, nil
}

type usage struct {
	count int
	bytes int64
}

func (u *usage) scan(dir *os.File, depth int) error {
	if depth > 32 || !private(dir) {
		return storage.ErrUnavailable
	}
	names, err := dir.Readdirnames(maxItems - u.count + 1)
	if err != nil && err != io.EOF {
		return err
	}
	u.count += len(names)
	if u.count > maxItems {
		return storage.ErrUnavailable
	}
	for _, name := range names {
		fd := int(dir.Fd())
		f, s, err := inspect(fd, name)
		if err != nil {
			return err
		}
		trusted := private(f)
		f.Close()
		if !trusted {
			return storage.ErrUnavailable
		}
		if s.Mode&unix.S_IFMT == unix.S_IFDIR {
			sub, err := open(fd, name, unix.O_DIRECTORY)
			if err != nil {
				return err
			}
			err = u.scan(sub, depth+1)
			sub.Close()
			if err != nil {
				return err
			}
		} else {
			if s.Size > quota-u.bytes {
				return storage.ErrUnavailable
			}
			u.bytes += s.Size
		}
	}
	return nil
}

func publish(parent int, name string, data []byte) error {
	temp := ".stage-" + rand.Text()
	fd, err := unix.Openat(parent, temp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(parent, temp, 0)
	f := os.NewFile(uintptr(fd), temp)
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return unix.Renameat2(parent, temp, parent, name, unix.RENAME_NOREPLACE)
}

func apply(base int, c storage.Change, data []byte) ([]byte, error) {
	if !c.Valid() || len(data) > storage.Limit || (c.Action == "upload") != (len(data) > 0) {
		return nil, storage.ErrUnavailable
	}
	root, err := open(base, "HomeLabsFiles", unix.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fd := int(root.Fd())
	if c.Read() {
		return readFile(fd, c.Path)
	}
	if !private(root) || unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) != nil {
		return nil, storage.ErrUnavailable
	}
	var u usage
	if err = u.scan(root, 0); err != nil {
		return nil, err
	}
	target := c.Target
	switch c.Action {
	case "mkdir", "upload":
		target = c.Path
	case "trash":
		target = ".trash-" + rand.Text()
	case "copy":
		data, err = readFile(fd, c.Path)
		if err != nil {
			return nil, err
		}
	}
	parent, err := open(fd, path.Dir(target), unix.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	dst := int(parent.Fd())
	if !private(parent) {
		return nil, storage.ErrUnavailable
	}
	name := path.Base(target)
	switch c.Action {
	case "upload", "copy", "mkdir":
		var fs unix.Statfs_t
		if u.count >= maxItems || u.bytes+int64(len(data)) > quota || unix.Fstatfs(dst, &fs) != nil || fs.Bavail*uint64(fs.Bsize) < uint64(len(data))+(4<<20) {
			return nil, storage.ErrUnavailable
		}
		if c.Action == "mkdir" {
			err = unix.Mkdirat(dst, name, 0700)
		} else {
			err = publish(dst, name, data)
		}
	default:
		src, err := open(fd, path.Dir(c.Path), unix.O_DIRECTORY)
		if err != nil {
			return nil, err
		}
		defer src.Close()
		if !private(src) {
			return nil, storage.ErrUnavailable
		}
		entry, s, err := inspect(int(src.Fd()), path.Base(c.Path))
		if err != nil {
			return nil, err
		}
		entry.Close()
		if s.Mode&unix.S_IFMT == unix.S_IFDIR && strings.Count(target, "/") > strings.Count(c.Path, "/") {
			return nil, storage.ErrUnavailable
		}
		if err = unix.Renameat2(int(src.Fd()), path.Base(c.Path), dst, name, unix.RENAME_NOREPLACE); err != nil {
			return nil, err
		}
		if err = unix.Fsync(int(src.Fd())); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	return nil, unix.Fsync(dst)
}

func Transfer(req storage.Transfer, data []byte) ([]byte, error) {
	fd, err := volume(req.Volume, !req.Read())
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	return apply(fd, req.Change, data)
}
