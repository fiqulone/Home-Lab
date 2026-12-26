package system

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"homelabs/internal/modules/storage"
)

type block struct {
	Name   string
	PKName string
	Number string `json:"maj:min"`
	Type   string
	UUID   string
	FSType string
	Size   uint64
	Rota   *bool
	Tran   string
	RO     bool
}

type mount struct {
	path                string
	readonly, ambiguous bool
}

func mounts(r io.Reader) (map[string]mount, error) {
	result := map[string]mount{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		f := strings.Fields(scanner.Text())
		if len(f) < 10 {
			return nil, storage.ErrUnavailable
		}
		_, duplicate := result[f[2]]
		result[f[2]] = mount{strings.ReplaceAll(f[4], `\040`, " "), strings.Contains(","+f[5]+",", ",ro,"), duplicate || f[3] != "/"}
	}
	return result, scanner.Err()
}

func deviceNumber(dev uint64) string { return fmt.Sprintf("%d:%d", unix.Major(dev), unix.Minor(dev)) }

func usage(item *storage.Observation, number string) {
	fd, err := unix.Openat2(unix.AT_FDCWD, item.Path, &unix.OpenHow{Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return
	}
	defer unix.Close(fd)
	var stat unix.Stat_t
	var fs unix.Statfs_t
	if unix.Fstat(fd, &stat) != nil || deviceNumber(stat.Dev) != number || unix.Fstatfs(fd, &fs) != nil || fs.Blocks == 0 || fs.Bsize <= 0 || fs.Bfree > fs.Blocks {
		return
	}
	total, used := fs.Blocks*uint64(fs.Bsize), (fs.Blocks-fs.Bfree)*uint64(fs.Bsize)
	item.Total, item.Used = &total, &used
}

func observations(blocks []block, paths map[string]mount) []storage.Observation {
	items := []storage.Observation{}
	parents := map[string]block{}
	counts := map[string]int{}
	for _, b := range blocks {
		parents[b.Name] = b
		counts[strings.ToLower(b.UUID)]++
	}
	for _, b := range blocks {
		if b.Type != "disk" && b.Type != "part" {
			continue
		}
		m := paths[b.Number]
		uuid := strings.ToLower(b.UUID)
		if !storage.UUID.MatchString(uuid) || len(uuid) > 64 {
			uuid = ""
		}
		item := storage.Observation{
			Device: storage.Device{UUID: uuid, Kind: "unknown", Filesystem: b.FSType, Capacity: b.Size,
				Health: "unknown", Status: "unregistered", Mounted: m.path != ""},
			Path: m.path, ReadOnly: b.RO || m.readonly,
		}
		parent := parents[b.PKName]
		item.Node, item.Number = b.Name, b.Number
		rota := b.Rota
		if rota == nil {
			rota = parent.Rota
		}
		switch {
		case b.Tran == "usb" || parent.Tran == "usb":
			item.Kind = "USB"
		case rota != nil && *rota:
			item.Kind = "HDD"
		case rota != nil:
			item.Kind = "SSD"
		}
		if uuid != "" && counts[uuid] > 1 || m.ambiguous {
			item.Status = "conflict"
		}
		switch b.FSType {
		case "ext4", "xfs", "btrfs", "exfat", "ntfs", "vfat":
			item.Eligible = uuid != "" && b.Size > 0 && item.Status != "conflict" && (!item.Mounted || storage.SafePath(item.Path))
		}
		if item.Mounted && !m.ambiguous && (storage.SafePath(item.Path) || item.Path == "/") {
			usage(&item, b.Number)
		}
		items = append(items, item)
	}
	return items
}

func Scan(ctx context.Context) (storage.Inventory, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/lsblk", "-J", "-b", "-l", "-o", "NAME,PKNAME,MAJ:MIN,TYPE,UUID,FSTYPE,SIZE,ROTA,TRAN,RO")
	if os.Geteuid() == 0 {
		cmd.Args = append(cmd.Args, "--properties-by", "blkid")
	}
	cmd.Env = []string{"LC_ALL=C"}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return storage.Inventory{}, err
	}
	if err := cmd.Start(); err != nil {
		return storage.Inventory{}, err
	}
	data, err := io.ReadAll(io.LimitReader(out, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		cancel()
	}
	if wait := cmd.Wait(); wait != nil || err != nil || len(data) > 1<<20 {
		return storage.Inventory{}, errors.New("lsblk failed")
	}
	var list struct{ Blockdevices []block }
	if json.Unmarshal(data, &list) != nil || list.Blockdevices == nil || len(list.Blockdevices) > 512 {
		return storage.Inventory{}, storage.ErrUnavailable
	}
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return storage.Inventory{}, err
	}
	defer f.Close()
	paths, err := mounts(f)
	if err != nil {
		return storage.Inventory{}, err
	}
	return storage.Inventory{At: time.Now().UTC(), Items: observations(list.Blockdevices, paths)}, nil
}
