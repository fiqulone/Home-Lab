package secrets

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func serviceACL(raw []byte, uid uint32) bool {
	if len(raw) != 44 || binary.LittleEndian.Uint32(raw) != 2 {
		return false
	}
	for i, expected := range []uint32{4<<16 | 1, 4<<16 | 2, 4, 4<<16 | 16, 32} {
		entry := raw[4+i*8:]
		if binary.LittleEndian.Uint32(entry) != expected || i == 1 && binary.LittleEndian.Uint32(entry[4:]) != uid {
			return false
		}
	}
	return true
}

func private(f *os.File, info os.FileInfo, dir string) bool {
	owner := info.Sys().(*syscall.Stat_t).Uid
	uid := uint32(os.Geteuid())
	if owner == uid && info.Mode().Perm()&0077 == 0 {
		return true
	}
	if owner != 0 || uid == 0 || info.Mode().Perm() != 0440 || filepath.Dir(dir) != "/run/credentials" {
		return false
	}
	var mount unix.Statfs_t
	fd := int(f.Fd())
	if unix.Fstatfs(fd, &mount) != nil || mount.Flags&unix.ST_RDONLY == 0 {
		return false
	}
	var acl [44]byte
	n, err := unix.Fgetxattr(fd, "system.posix_acl_access", acl[:])
	return err == nil && serviceACL(acl[:n], uid)
}

func ReadCredential(name string, limit int64) ([]byte, error) {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if !filepath.IsAbs(dir) || filepath.Base(name) != name || limit <= 0 {
		return nil, os.ErrInvalid
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit || !private(f, info, dir) {
		return nil, os.ErrPermission
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != info.Size() {
		clear(data)
		return nil, os.ErrInvalid
	}
	return data, nil
}
