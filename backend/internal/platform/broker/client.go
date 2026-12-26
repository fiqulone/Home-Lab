package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"homelabs/internal/modules/backup"
	"homelabs/internal/modules/database"
	"homelabs/internal/modules/storage"
	"net"
	"os"
	"path/filepath"
	"time"

	"homelabs/internal/worker/protocol"
)

func Snapshot(ctx context.Context, task backup.Task) (backup.Evidence, error) {
	var result backup.Evidence
	id, err := protocol.Resolve("backup")
	if err != nil || os.Geteuid() != id.PanelUID || !task.Valid() {
		return result, protocol.ErrDenied
	}
	packet, err := json.Marshal(task)
	if err != nil {
		return result, err
	}
	var reply [4096]byte
	n, err := exchange(ctx, id.Profile.Directory(), id, append([]byte("SNAP "), packet...), reply[:])
	if err != nil || n >= len(reply) || json.Unmarshal(reply[:n], &result) != nil || len(result.Digest) != 64 || result.Size < 1 || result.Version == "" {
		return backup.Evidence{}, protocol.ErrDenied
	}
	return result, nil
}

func Archive(ctx context.Context, target string) (backup.Reference, error) {
	var ref backup.Reference
	id, err := protocol.Resolve("backup")
	if err != nil || os.Geteuid() != id.PanelUID || target != "" && len(target) != 64 {
		return ref, protocol.ErrDenied
	}
	var reply [1024]byte
	n, err := exchange(ctx, id.Profile.Directory(), id, []byte("ARCHIVE "+target), reply[:])
	if err != nil || n >= len(reply) || json.Unmarshal(reply[:n], &ref) != nil || !backup.ID.MatchString(ref.ID) || len(ref.Target) != 64 {
		return backup.Reference{}, protocol.ErrDenied
	}
	return ref, nil
}

func Check(ctx context.Context, profile protocol.Profile) error {
	id, err := protocol.Resolve(profile)
	if err != nil {
		return err
	}
	if os.Geteuid() != id.PanelUID {
		return protocol.ErrDenied
	}
	return probe(ctx, profile.Directory(), id)
}

func probe(ctx context.Context, dir string, id protocol.Identity) error {
	var reply [16]byte
	n, err := exchange(ctx, dir, id, protocol.Probe(id.Profile).Packet(), reply[:])
	if err != nil {
		return err
	}
	if string(reply[:n]) != "HL1 ready" {
		return protocol.ErrDenied
	}
	return nil
}

func Objects(ctx context.Context, name, target string) (database.Catalog, error) {
	var result database.Catalog
	id, err := protocol.Resolve("database")
	if err != nil || os.Geteuid() != id.PanelUID || !database.ID.MatchString(name) || len(target) != 64 {
		return result, protocol.ErrDenied
	}
	var reply [32768]byte
	n, err := exchange(ctx, id.Profile.Directory(), id, []byte("OBJECTS "+target+" "+name), reply[:])
	if err != nil || n >= len(reply) || json.Unmarshal(reply[:n], &result) != nil || result.Objects == nil || len(result.Objects) > 100 {
		return database.Catalog{}, protocol.ErrDenied
	}
	return result, nil
}

func Vaults(ctx context.Context, name string) ([]database.Reference, error) {
	id, err := protocol.Resolve("database")
	if err != nil || os.Geteuid() != id.PanelUID || name != "" && !database.ID.MatchString(name) {
		return nil, protocol.ErrDenied
	}
	var reply [32768]byte
	n, err := exchange(ctx, id.Profile.Directory(), id, []byte("VAULT "+name), reply[:])
	var list []database.Reference
	if err != nil || n >= len(reply) || json.Unmarshal(reply[:n], &list) != nil || list == nil || len(list) > 64 {
		return nil, protocol.ErrDenied
	}
	return list, nil
}

func Entries(ctx context.Context, req storage.Listing) (storage.Page, error) {
	var page storage.Page
	id, err := protocol.Resolve("files")
	if err != nil || os.Geteuid() != id.PanelUID {
		return page, protocol.ErrDenied
	}
	packet, err := json.Marshal(req)
	if err != nil {
		return page, err
	}
	reply := make([]byte, 131072)
	n, err := exchange(ctx, id.Profile.Directory(), id, append([]byte("LIST "), packet...), reply)
	if err != nil || n == len(reply) || json.Unmarshal(reply[:n], &page) != nil || page.Items == nil {
		return storage.Page{}, storage.ErrUnavailable
	}
	return page, nil
}

func exchange(ctx context.Context, dir string, id protocol.Identity, packet, reply []byte) (int, error) {
	var n int
	err := communicate(ctx, dir, id, packet, func(c net.Conn) error { var err error; n, err = c.Read(reply); return err })
	return n, err
}

func Transfer(ctx context.Context, req storage.Transfer, data []byte) ([]byte, error) {
	id, err := protocol.Resolve("files")
	if err != nil || os.Geteuid() != id.PanelUID {
		return nil, protocol.ErrDenied
	}
	packet, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	var result []byte
	err = communicate(ctx, id.Profile.Directory(), id, append([]byte("FILE "), packet...), func(c net.Conn) error {
		if err := protocol.Send(c, data); err != nil {
			return err
		}
		var e error
		result, e = protocol.Receive(c, storage.Limit)
		return e
	})
	return result, err
}

func Database(ctx context.Context, req database.Request) (database.Result, error) {
	var result database.Result
	id, err := protocol.Resolve("database")
	if err != nil || os.Geteuid() != id.PanelUID || !req.Valid() {
		return result, protocol.ErrDenied
	}
	data, err := json.Marshal(req)
	if err != nil {
		return result, err
	}
	err = communicate(ctx, id.Profile.Directory(), id, append([]byte("DATA "), data...), func(c net.Conn) error {
		raw, e := protocol.Receive(c, 128<<10)
		if e != nil {
			return e
		}
		defer clear(raw)
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		return decoder.Decode(&result)
	})
	return result, err
}

func communicate(ctx context.Context, dir string, id protocol.Identity, packet []byte, run func(net.Conn) error) error {
	timeout := protocol.Timeout
	if id.Profile == "database" || id.Profile == "backup" {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "unixpacket", filepath.Join(dir, "worker.sock"))
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := protocol.VerifyPeer(conn.(*net.UnixConn), id.WorkerUID); err != nil {
		return err
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if _, err := conn.Write(packet); err != nil {
		return err
	}
	return run(conn)
}
