package applications

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sort"
	"syscall"
	"time"
)

func PublishedPorts(ctx context.Context) ([]int, bool) {
	used, err := inventory(ctx)
	ports := make([]int, 0, len(used))
	for n := range used {
		ports = append(ports, n)
	}
	sort.Ints(ports)
	return ports, err == nil
}

type Conflict struct {
	Index      int `json:"index"`
	Host       int `json:"host"`
	Suggestion int `json:"suggestion"`
}

func inventory(ctx context.Context) (map[int]bool, error) {
	d := net.Dialer{Timeout: time.Second}
	c, err := d.DialContext(ctx, "unix", "/run/homelabs-ports.sock")
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if err = c.SetDeadline(time.Now().Add(6 * time.Second)); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(c, 1<<20))
	var ports []int
	if err != nil || len(raw) >= 1<<20 || json.Unmarshal(raw, &ports) != nil || ports == nil {
		return nil, errors.New("port inventory unavailable")
	}
	used := map[int]bool{}
	for _, n := range ports {
		if n < 1 || n > 65535 {
			return nil, errors.New("invalid port")
		}
		used[n] = true
	}
	return used, nil
}

func bindPort(n int) (int, error) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	if err = syscall.Bind(fd, &syscall.SockaddrInet4{Port: n, Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		syscall.Close(fd)
		return -1, err
	}
	return fd, nil
}

func available(n int, used map[int]bool) (bool, error) {
	if n < 1024 || n > 65535 || n == 8080 || n == 8443 || used[n] {
		return false, nil
	}
	fd, err := bindPort(n)
	if errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EACCES) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, syscall.Close(fd)
}

func conflicts(ports []Port, used map[int]bool) ([]Conflict, error) {
	var result []Conflict
	for i, p := range ports {
		ok, err := available(p.Host, used)
		if err != nil {
			return nil, err
		}
		if !ok {
			result = append(result, Conflict{Index: i, Host: p.Host})
		}
		used[p.Host] = true
	}
	for i, c := range result {
		for offset := 1; offset <= 32; offset++ {
			n := c.Host + offset
			if n > 65535 || n < 1024 {
				n = 10000 + offset
			}
			ok, err := available(n, used)
			if err != nil {
				return nil, err
			}
			if ok {
				result[i].Suggestion = n
				used[n] = true
				break
			}
		}
	}
	return result, nil
}

func (v *Validation) CheckPorts(ctx context.Context, ports []Port) {
	if len(ports) == 0 || len(ports) > 4 {
		return
	}
	used, err := inventory(ctx)
	if err == nil {
		v.Conflicts, err = conflicts(ports, used)
		if err == nil && len(v.Conflicts) == 0 {
			err = RecheckBindings(ports)
		}
	}
	if err != nil {
		v.Valid = false
		v.Issues = append(v.Issues, "Pemeriksaan port host atau Docker gagal. Coba lagi setelah inventaris tersedia.")
	} else if len(v.Conflicts) > 0 {
		v.Valid = false
		v.Issues = append(v.Issues, "Port host bentrok. Pilih port lain lalu validasi ulang.")
	}
}

func RecheckBindings(ports []Port) error {
	for _, p := range ports {
		fd, err := bindPort(p.Host)
		if err != nil {
			return err
		}
		defer syscall.Close(fd)
	}
	return nil
}
