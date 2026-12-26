package monitor

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"
	"time"
)

type Usage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type Snapshot struct {
	At      time.Time `json:"at"`
	CPU     *float64  `json:"cpu"`
	RAM     *Usage    `json:"ram"`
	Storage *Usage    `json:"storage"`
}

type ticks struct{ total, idle uint64 }

func cpu(r io.Reader) ticks {
	var label string
	var user, nice, system, idle, wait, irq, soft, steal uint64
	if _, err := fmt.Fscan(r, &label, &user, &nice, &system, &idle, &wait, &irq, &soft, &steal); err != nil || label != "cpu" {
		return ticks{}
	}
	return ticks{user + nice + system + idle + wait + irq + soft + steal, idle + wait}
}

func percent(a, b ticks) *float64 {
	if a.total == 0 || b.total <= a.total || b.idle < a.idle || b.idle-a.idle > b.total-a.total {
		return nil
	}
	v := 100 * (1 - float64(b.idle-a.idle)/float64(b.total-a.total))
	return &v
}

func memory(r io.Reader) *Usage {
	scanner := bufio.NewScanner(r)
	var total uint64
	for scanner.Scan() {
		var field, unit string
		var n uint64
		if _, err := fmt.Sscan(scanner.Text(), &field, &n, &unit); err != nil || unit != "kB" {
			continue
		}
		if field == "MemTotal:" {
			total = n
		}
		if field == "MemAvailable:" && total > 0 && n <= total {
			return &Usage{(total - n) * 1024, total * 1024}
		}
	}
	return nil
}

type Pulse struct {
	mu      sync.Mutex
	dir     string
	last    ticks
	history []Snapshot
}

func New(dir string) *Pulse { return &Pulse{dir: dir} }

func (p *Pulse) Sample() []Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	for len(p.history) > 0 && now.Sub(p.history[0].At) >= time.Minute {
		p.history = p.history[1:]
	}
	if n := len(p.history); n > 0 && now.Sub(p.history[n-1].At) < time.Second {
		return append([]Snapshot(nil), p.history...)
	}
	s := Snapshot{At: now}
	if f, err := os.Open("/proc/stat"); err == nil {
		current := cpu(bufio.NewReader(f))
		f.Close()
		if len(p.history) > 0 {
			s.CPU = percent(p.last, current)
		}
		p.last = current
	} else {
		p.last = ticks{}
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		s.RAM = memory(f)
		f.Close()
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(p.dir, &fs) == nil && fs.Blocks > 0 && fs.Bfree <= fs.Blocks && fs.Bsize > 0 {
		s.Storage = &Usage{(fs.Blocks - fs.Bfree) * uint64(fs.Bsize), fs.Blocks * uint64(fs.Bsize)}
	}
	p.history = append(p.history, s)
	return append([]Snapshot(nil), p.history...)
}
