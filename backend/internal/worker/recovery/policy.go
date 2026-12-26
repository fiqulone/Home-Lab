package recovery

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const Base = "/mnt/homelabs"
const Report = "/run/homelabs-recovery/result.json"

var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var container = regexp.MustCompile(`^[a-f0-9]{64}$`)
var ErrDenied = errors.New("invalid recovery policy")

type Policy struct {
	Volumes    map[string]uint64   `json:"volumes"`
	Containers map[string][]string `json:"containers"`
}

type State struct {
	Status  string
	Reason  string
	MountID string
	Number  string
}

type Result struct {
	At      time.Time
	Volumes map[string]State
}

func Load(path string, uid int, target any) error {
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != uid || info.Size() > 1<<20 {
		return ErrDenied
	}
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		return ErrDenied
	}
	return nil
}

func Config() (Policy, error) {
	var p Policy
	if err := Load("/etc/homelabs/recovery.json", 0, &p); err != nil {
		return p, err
	}
	return p, p.Validate()
}

func (p Policy) Validate() error {
	if len(p.Volumes) == 0 || len(p.Volumes) > 64 || len(p.Containers) > 64 {
		return ErrDenied
	}
	for id, size := range p.Volumes {
		if !uuid.MatchString(id) || size == 0 {
			return ErrDenied
		}
	}
	for id, required := range p.Containers {
		if !container.MatchString(id) || len(required) == 0 || len(required) > 64 {
			return ErrDenied
		}
		seen := map[string]bool{}
		for _, v := range required {
			if p.Volumes[v] == 0 || seen[v] {
				return ErrDenied
			}
			seen[v] = true
		}
	}
	return nil
}

func Current(id string) (State, error) {
	if !uuid.MatchString(id) {
		return State{}, ErrDenied
	}
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return State{}, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	var state State
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			return State{}, ErrDenied
		}
		if fields[4] != Base+"/"+id {
			continue
		}
		if state.MountID != "" || fields[3] != "/" || !strings.Contains(scanner.Text(), " - ext4 ") {
			return State{}, ErrDenied
		}
		opts := "," + fields[5] + ","
		for _, opt := range []string{"nodev", "nosuid", "noexec"} {
			if !strings.Contains(opts, ","+opt+",") {
				return State{}, ErrDenied
			}
		}
		state = State{Status: "mounted", MountID: fields[0], Number: fields[2]}
		if strings.Contains(opts, ",ro,") {
			state.Status = "readonly"
		}
	}
	return state, scanner.Err()
}

func Save(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|unix.O_NOFOLLOW, 0644)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Chmod(0644); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func Audit(action, id, outcome string) error {
	_, err := fmt.Fprintf(os.Stderr, "time=%s actor=local-recovery uid=%d action=%s resource=%s outcome=%s\n", time.Now().UTC().Format(time.RFC3339), os.Geteuid(), action, id, outcome)
	return err
}
