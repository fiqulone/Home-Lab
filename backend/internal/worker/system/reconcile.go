package system

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"homelabs/internal/modules/storage"
	"homelabs/internal/worker/recovery"
)

func compare(inv *storage.Inventory, dir string) error {
	f, err := os.OpenFile(filepath.Join(dir, "approved.json"), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Mode() != 0640 || info.Size() > 1<<20 {
		return storage.ErrUnavailable
	}
	var approved []storage.Approved
	if json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&approved) != nil || len(approved) > 512 {
		return storage.ErrUnavailable
	}
	results := make(map[string]storage.Result)
	var report recovery.Result
	fresh := recovery.Load(recovery.Report, 0, &report) == nil && time.Since(report.At) >= 0 && time.Since(report.At) < time.Minute
	for _, a := range approved {
		d := inv.Reconcile(a)
		if s, ok := report.Volumes[a.UUID]; ok && fresh && a.Manager == "panel" {
			switch s.Status {
			case "needs_check", "blocked", "conflict":
				d.Status, d.Reason = s.Status, s.Reason
			case "mounted", "readonly":
				if item, unique := inv.Find(a.UUID); unique && item.Path == a.Path && item.Number == s.Number && d.Mounted {
					d.Status = s.Status
				}
			}
		}
		results[a.UUID] = storage.Result{Approved: a, Device: d}
	}
	inv.Results = results
	return nil
}

func publish(ctx context.Context, dir string) error {
	inv, err := Scan(ctx)
	if err != nil {
		return err
	}
	if err := compare(&inv, storage.RegistryDir); err != nil && !os.IsNotExist(err) {
		log.Print("registry snapshot unavailable")
	}
	f, err := os.CreateTemp(dir, ".scan-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := json.NewEncoder(f).Encode(inv); err != nil {
		return err
	}
	if err := f.Chmod(0640); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "inventory.json"))
}

func watch(ctx context.Context, dir string, events chan<- struct{}) error {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "udev")
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_MOVED_TO|unix.IN_DELETE|unix.IN_CLOSE_WRITE|unix.IN_MOVED_FROM); err != nil {
		f.Close()
		return err
	}
	go receive(ctx, f, dir, events)
	return nil
}

func receive(ctx context.Context, f *os.File, dir string, events chan<- struct{}) {
	defer f.Close()
	stop := context.AfterFunc(ctx, func() { f.Close() })
	defer stop()
	buf := make([]byte, 16384)
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= n; {
			size := int(binary.NativeEndian.Uint32(buf[offset+12 : offset+16]))
			offset += unix.SizeofInotifyEvent
			if size == 0 || offset < n && (buf[offset] == 'b' || dir == storage.RegistryDir) {
				select {
				case events <- struct{}{}:
				default:
				}
			}
			offset += size
		}
	}
}

func ready() {
	if name := os.Getenv("NOTIFY_SOCKET"); name != "" {
		c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: name, Net: "unixgram"})
		if err == nil {
			defer c.Close()
			c.SetWriteDeadline(time.Now().Add(time.Second))
			c.Write([]byte("READY=1"))
		}
	}
}

func Run(ctx context.Context, dir string) {
	events := make(chan struct{}, 1)
	for _, dir := range []string{"/run/udev/data", storage.RegistryDir} {
		if err := watch(ctx, dir, events); err != nil {
			log.Print("inventory event source unavailable; using timer")
		}
	}
	run(ctx, events, func() error { return publish(ctx, dir) }, ready, 30*time.Second, 500*time.Millisecond)
}

func run(ctx context.Context, events <-chan struct{}, scan func() error, started func(), interval, debounce time.Duration) {
	retry := time.Second
	delay := interval
	for ctx.Err() == nil {
		if err := scan(); err != nil {
			log.Print("inventory scan failed")
			delay = min(retry, interval)
			retry = min(2*retry, interval)
		} else {
			retry = time.Second
			delay = interval
		}
		if started != nil {
			started()
			started = nil
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		case <-events:
			select {
			case <-ctx.Done():
				return
			case <-time.After(debounce):
			}
			select {
			case <-events:
			default:
			}
		}
	}
}
