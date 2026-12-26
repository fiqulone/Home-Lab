package system

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/user"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"homelabs/internal/modules/storage"
	"homelabs/internal/worker/recovery"
)

var blockName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func trustedDir(fd int) bool {
	var st unix.Stat_t
	return unix.Fstat(fd, &st) == nil && st.Uid == 0 && st.Mode&0022 == 0
}

func protect(id string) (*os.File, error) {
	base, err := unix.Openat2(unix.AT_FDCWD, recovery.Base, &unix.OpenHow{Flags: unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return nil, err
	}
	defer unix.Close(base)
	if !trustedDir(base) || !storage.UUID.MatchString(id) {
		return nil, recovery.ErrDenied
	}
	if err := unix.Mkdirat(base, id, 0755); err != nil && err != unix.EEXIST {
		return nil, err
	}
	fd, err := unix.Openat2(base, id, &unix.OpenHow{Flags: unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV | unix.RESOLVE_BENEATH})
	if err != nil {
		return nil, err
	}
	dir := os.NewFile(uintptr(fd), id)
	if _, err := dir.Readdirnames(1); err != io.EOF || !trustedDir(fd) {
		dir.Close()
		return nil, recovery.ErrDenied
	}
	const immutable = 0x10
	flags, err := unix.IoctlGetInt(fd, unix.FS_IOC_GETFLAGS)
	if err == nil && flags&immutable == 0 {
		err = unix.IoctlSetPointerInt(fd, unix.FS_IOC_SETFLAGS, flags|immutable)
	}
	if err != nil {
		dir.Close()
		return nil, err
	}
	flags, err = unix.IoctlGetInt(fd, unix.FS_IOC_GETFLAGS)
	if err != nil || flags&immutable == 0 {
		dir.Close()
		return nil, recovery.ErrDenied
	}
	return dir, nil
}

func cleanExt4(block []byte, id string) bool {
	if len(block) != 1024 {
		return false
	}
	le := binary.LittleEndian
	return le.Uint16(block[56:]) == 0xef53 && le.Uint16(block[58:]) == 1 && le.Uint32(block[96:])&4 == 0 &&
		hex.EncodeToString(block[104:120]) == strings.ReplaceAll(id, "-", "")
}

func restore(a storage.Approved, inv storage.Inventory) recovery.State {
	id := a.UUID
	fail := func(status, reason string) recovery.State { return recovery.State{Status: status, Reason: reason} }
	current, err := recovery.Current(id)
	if err != nil {
		return fail("blocked", "unexpected_mount")
	}
	item, unique := inv.Find(id)
	if current.MountID == "" {
		if recovery.Audit("guard", id, "attempt") != nil {
			return fail("blocked", "audit_failed")
		}
	}
	conflict := !unique && item.UUID != "" || item.Status == "conflict" || unique && (item.Capacity != a.Capacity || item.Filesystem != "ext4")
	if current.MountID != "" && conflict {
		return fail("conflict", "identity_changed")
	}
	if current.MountID != "" {
		if !unique || current.Number != item.Number || item.Path != a.Path {
			return fail("blocked", "wrong_device")
		}
		return current
	}
	dir, err := protect(id)
	if err != nil {
		return fail("blocked", "unsafe_directory")
	}
	defer dir.Close()
	if conflict {
		return fail("conflict", "identity_changed")
	}
	if unique && item.Mounted {
		return fail("blocked", "mounted_elsewhere")
	}
	if !unique {
		return fail("missing", "not_detected")
	}
	if !blockName.MatchString(item.Node) || item.ReadOnly {
		return fail("needs_check", "device_unavailable")
	}
	f, err := os.OpenFile("/dev/"+item.Node, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return fail("needs_check", "open_failed")
	}
	defer f.Close()
	fd := int(f.Fd())
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFBLK || deviceNumber(st.Rdev) != item.Number {
		return fail("blocked", "device_changed")
	}
	size, err := unix.IoctlGetInt(fd, unix.BLKGETSIZE64)
	if err != nil || uint64(size) != a.Capacity {
		return fail("conflict", "capacity_changed")
	}
	buf := make([]byte, 1024)
	if _, err := f.ReadAt(buf, 1024); err != nil || !cleanExt4(buf, id) {
		return fail("needs_check", "unclean_or_invalid")
	}
	if recovery.Audit("mount", id, "attempt") != nil {
		return fail("blocked", "audit_failed")
	}
	source := fmt.Sprintf("/proc/self/fd/%d", fd)
	target := fmt.Sprintf("/proc/self/fd/%d", dir.Fd())
	if err := unix.Mount(source, target, "ext4", unix.MS_NODEV|unix.MS_NOSUID|unix.MS_NOEXEC, "errors=remount-ro"); err != nil {
		return fail("needs_check", "mount_failed")
	}
	current, err = recovery.Current(id)
	if err != nil || current.Number != item.Number {
		return fail("blocked", "verification_failed")
	}
	return current
}

func Recover(ctx context.Context, p recovery.Policy) error {
	lock, err := os.Open(storage.RegistryDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_SH|unix.LOCK_NB); err != nil {
		return err
	}
	panel, err := user.Lookup("homelabs")
	if err != nil {
		return err
	}
	uid, err := strconv.Atoi(panel.Uid)
	if err != nil || uid <= 0 {
		return recovery.ErrDenied
	}
	var list []storage.Approved
	if err := recovery.Load(storage.RegistryDir+"/approved.json", uid, &list); err != nil {
		return err
	}
	inv, err := Scan(ctx)
	if err != nil {
		return err
	}
	report := recovery.Result{At: time.Now().UTC(), Volumes: map[string]recovery.State{}}
	for _, a := range list {
		size, ok := p.Volumes[a.UUID]
		if !ok || a.Manager != "panel" || a.Path != recovery.Base+"/"+a.UUID || a.Filesystem != "ext4" || a.Capacity != size {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		state := restore(a, inv)
		if err := recovery.Audit("reconcile", a.UUID, state.Status); err != nil {
			return err
		}
		report.Volumes[a.UUID] = state
	}
	return recovery.Save(recovery.Report, report)
}
