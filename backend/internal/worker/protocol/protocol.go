package protocol

import (
	"errors"
	"net"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type Profile string
type Operation string

const (
	Readiness Operation = "readiness"
	Timeout             = 2 * time.Second
)

var ErrDenied = errors.New("worker request denied")

func (p Profile) Valid() bool {
	switch p {
	case "files", "docker", "database", "backup", "terminal", "system":
		return true
	}
	return false
}

type Identity struct {
	Profile   Profile
	PanelUID  int
	WorkerUID int
	GroupID   int
}

func Resolve(p Profile) (Identity, error) {
	if !p.Valid() {
		return Identity{}, ErrDenied
	}
	panel, err := user.Lookup("homelabs")
	if err != nil {
		return Identity{}, err
	}
	worker, err := user.Lookup("homelabs-" + string(p))
	if err != nil {
		return Identity{}, err
	}
	profileGroup, err := user.LookupGroup("homelabs-" + string(p))
	if err != nil || profileGroup.Gid != worker.Gid || panel.Gid == worker.Gid {
		return Identity{}, ErrDenied
	}
	panelID, e1 := strconv.Atoi(panel.Uid)
	workerID, e2 := strconv.Atoi(worker.Uid)
	group, e3 := strconv.Atoi(worker.Gid)
	if e1 != nil || e2 != nil || e3 != nil || panelID <= 0 || workerID <= 0 || group <= 0 || panelID == workerID {
		return Identity{}, ErrDenied
	}
	return Identity{p, panelID, workerID, group}, nil
}

func (p Profile) Directory() string {
	return filepath.Join("/run/homelabs", string(p))
}

func VerifyPeer(conn *net.UnixConn, uid int) error {
	if uid <= 0 {
		return ErrDenied
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var peer *unix.Ucred
	var sockErr error
	err = raw.Control(func(fd uintptr) {
		peer, sockErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	})
	if err != nil || sockErr != nil || peer == nil || int(peer.Uid) != uid {
		return ErrDenied
	}
	return nil
}

type Request struct {
	Profile   Profile
	Operation Operation
	Scope     string
}

func Probe(p Profile) Request {
	return Request{p, Readiness, string(p) + ":self"}
}

func (r Request) Packet() []byte {
	return []byte(strings.Join([]string{"HL1", string(r.Profile), string(r.Operation), r.Scope}, " "))
}

func Allowed(p Profile, packet []byte) bool {
	return p.Valid() && string(packet) == string(Probe(p).Packet())
}
