package worker

import (
	"context"
	"encoding/json"
	"errors"
	"homelabs/internal/modules/backup"
	"homelabs/internal/modules/database"
	"homelabs/internal/modules/storage"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"homelabs/internal/worker/archive"
	"homelabs/internal/worker/files"
	"homelabs/internal/worker/protocol"
	"homelabs/internal/worker/system"
	"homelabs/internal/worker/vaults"
)

func Serve(ctx context.Context, profile protocol.Profile) error {
	id, err := protocol.Resolve(profile)
	if err != nil {
		return err
	}
	return serve(ctx, profile.Directory(), id)
}

func serve(ctx context.Context, dir string, id protocol.Identity) error {
	if !id.Profile.Valid() || id.WorkerUID <= 0 || id.PanelUID <= 0 || id.PanelUID == id.WorkerUID ||
		id.GroupID <= 0 || os.Geteuid() != id.WorkerUID || os.Getegid() != id.GroupID {
		return protocol.ErrDenied
	}
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	info, err := handle.Stat()
	if err != nil {
		return err
	}
	stat := info.Sys().(*syscall.Stat_t)
	if info.Mode() != os.ModeDir|0750 || int(stat.Uid) != id.WorkerUID || int(stat.Gid) != id.GroupID {
		return protocol.ErrDenied
	}
	if err := syscall.Flock(int(handle.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	path := filepath.Join(dir, "worker.sock")
	if old, err := os.Lstat(path); err == nil && old.Mode()&os.ModeSocket != 0 {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	listener, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chmod(path, 0660); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	if id.Profile == "system" {
		lifetime, cancel := context.WithCancel(ctx)
		defer cancel()
		go system.Run(lifetime, dir)
	}
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) && ctx.Err() != nil {
				return nil
			}
			return err
		}
		respond(conn, id)
	}
}

func respond(conn *net.UnixConn, id protocol.Identity) {
	defer conn.Close()
	if protocol.VerifyPeer(conn, id.PanelUID) != nil || conn.SetDeadline(time.Now().Add(protocol.Timeout)) != nil {
		return
	}
	var packet [8192]byte
	n, err := conn.Read(packet[:])
	if err == nil && id.Profile == "backup" && n > 5 && n < len(packet) && string(packet[:5]) == "SNAP " {
		var task backup.Task
		if json.Unmarshal(packet[5:n], &task) != nil || !task.Valid() || conn.SetDeadline(time.Now().Add(9*time.Second)) != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		proof, e := archive.Execute(ctx, task)
		if e == nil {
			data, _ := json.Marshal(proof)
			conn.Write(data)
		}
		return
	}
	if err == nil && id.Profile == "backup" && (n == 8 || n == 72) && string(packet[:8]) == "ARCHIVE " {
		if conn.SetDeadline(time.Now().Add(9*time.Second)) != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		ref, e := archive.Read(ctx, string(packet[8:n]))
		if e == nil {
			data, _ := json.Marshal(ref)
			conn.Write(data)
		}
		return
	}
	if err == nil && id.Profile == "database" && n > 5 && n < len(packet) && string(packet[:5]) == "DATA " {
		var req database.Request
		if json.Unmarshal(packet[5:n], &req) != nil || !req.Valid() || conn.SetDeadline(time.Now().Add(9*time.Second)) != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		out, e := vaults.Execute(ctx, req)
		if e != nil {
			return
		}
		raw, e := json.Marshal(out)
		defer clear(raw)
		if e == nil && len(raw) <= 128<<10 {
			protocol.Send(conn, raw)
		}
		return
	}
	if err == nil && id.Profile == "database" && n >= 6 && n <= 54 && string(packet[:6]) == "VAULT " {
		if data, e := vaults.Read(string(packet[6:n]), ""); e == nil {
			conn.Write(data)
		}
		return
	}
	if err == nil && id.Profile == "database" && n >= 74 && n <= 121 && string(packet[:8]) == "OBJECTS " && packet[72] == ' ' {
		if data, e := vaults.Read(string(packet[73:n]), string(packet[8:72])); e == nil && len(data) < 32768 {
			conn.Write(data)
		}
		return
	}
	if err == nil && n < len(packet) && id.Profile == "files" && n > 5 && string(packet[:5]) == "FILE " {
		var req storage.Transfer
		if json.Unmarshal(packet[5:n], &req) != nil || !req.Valid() {
			return
		}
		data, err := protocol.Receive(conn, storage.Limit)
		if err != nil {
			return
		}
		out, err := files.Transfer(req, data)
		if err == nil {
			protocol.Send(conn, out)
		}
		return
	}
	if err == nil && n < len(packet) && id.Profile == "files" && n > 5 && string(packet[:5]) == "LIST " {
		if data, e := files.List(packet[5:n]); e == nil && len(data) < 131072 {
			conn.Write(data)
			return
		}
	}
	if err != nil || n == len(packet) || !protocol.Allowed(id.Profile, packet[:n]) {
		conn.Write([]byte("HL1 denied"))
		return
	}
	conn.Write([]byte("HL1 ready"))
}
