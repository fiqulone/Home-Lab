package storage

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"homelabs/internal/worker/protocol"
)

var ErrUnavailable = errors.New("inventory unavailable")
var UUID = regexp.MustCompile(`^[a-f0-9]{4,32}(-[a-f0-9]{1,32}){0,5}$`)

type Device struct {
	UUID       string  `json:"uuid"`
	Kind       string  `json:"kind"`
	Filesystem string  `json:"filesystem"`
	Capacity   uint64  `json:"capacity"`
	Used       *uint64 `json:"used"`
	Total      *uint64 `json:"total"`
	Health     string  `json:"health"`
	Status     string  `json:"status"`
	Reason     string  `json:"reason,omitempty"`
	Mounted    bool    `json:"mounted"`
	Eligible   bool    `json:"eligible"`
	Browse     bool    `json:"browse,omitempty"`
	Write      bool    `json:"write,omitempty"`
	Download   bool    `json:"download,omitempty"`
}

type Observation struct {
	Device
	Node     string `json:"-"`
	Number   string `json:"-"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly"`
}

type Inventory struct {
	At      time.Time
	Items   []Observation
	Results map[string]Result
}

type Result struct {
	Approved Approved
	Device   Device
}

type Approved struct {
	UUID, Path, Filesystem string
	Manager                string
	Capacity               uint64
}

func SafePath(path string) bool {
	return filepath.Clean(path) == path && !strings.ContainsAny(path, "\x00\r\n") &&
		(strings.HasPrefix(path, "/mnt/") || strings.HasPrefix(path, "/media/") || strings.HasPrefix(path, "/srv/"))
}

func (i Inventory) Find(uuid string) (Observation, bool) {
	var found Observation
	count := 0
	for _, item := range i.Items {
		if item.UUID == uuid {
			found = item
			count++
		}
	}
	return found, count == 1
}

func (i Inventory) Reconcile(a Approved) Device {
	if result, ok := i.Results[a.UUID]; ok && result.Approved == a {
		return result.Device
	}
	d := Device{UUID: a.UUID, Filesystem: a.Filesystem, Capacity: a.Capacity, Kind: "unknown", Health: "unknown", Status: "missing"}
	item, unique := i.Find(a.UUID)
	if !unique {
		if item.UUID != "" {
			d.Status = "conflict"
		}
		return d
	}
	d.Kind = item.Kind
	switch {
	case item.Status == "conflict" || item.Capacity != a.Capacity || item.Filesystem != a.Filesystem:
		d.Status = "conflict"
	case !item.Mounted:
		d.Status = "unmounted"
	case item.Path != a.Path || !SafePath(item.Path):
		d.Status = "blocked"
	default:
		d.Mounted = true
		d.Status = "mounted"
		if item.ReadOnly {
			d.Status = "readonly"
		}
		d.Used, d.Total = item.Used, item.Total
	}
	return d
}

func Read() (Inventory, error) {
	id, err := protocol.Resolve("system")
	if err != nil {
		return Inventory{}, ErrUnavailable
	}
	f, err := os.OpenFile(filepath.Join(id.Profile.Directory(), "inventory.json"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Inventory{}, ErrUnavailable
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Mode() != 0640 || int(info.Sys().(*syscall.Stat_t).Uid) != id.WorkerUID || info.Size() > 1<<20 {
		return Inventory{}, ErrUnavailable
	}
	var inv Inventory
	if json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&inv) != nil || inv.Items == nil || len(inv.Items) > 512 || time.Since(inv.At) > 45*time.Second || inv.At.After(time.Now()) {
		return Inventory{}, ErrUnavailable
	}
	return inv, nil
}
