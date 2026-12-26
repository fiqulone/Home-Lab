package worker

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"homelabs/internal/worker/protocol"
)

func TestPeerIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.sock")
	addr := &net.UnixAddr{Name: path, Net: "unixpacket"}
	listener, err := net.ListenUnix("unixpacket", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialUnix("unixpacket", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	conn, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	uid := os.Geteuid()
	if protocol.VerifyPeer(conn, uid+1) == nil || protocol.VerifyPeer(conn, 0) == nil {
		t.Fatal("invalid peer accepted")
	}
	if uid != 0 && protocol.VerifyPeer(conn, uid) != nil {
		t.Fatal("expected peer rejected")
	}
}

func TestWorkerLifecycle(t *testing.T) {
	if os.Geteuid() == 0 || os.Getegid() == 0 {
		t.Skip("requires non-root test user")
	}
	dir := t.TempDir()
	id := protocol.Identity{Profile: "files", WorkerUID: os.Geteuid(), GroupID: os.Getegid(), PanelUID: os.Geteuid() + 1}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := os.Chmod(dir, 0750); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, dir, id) }()
	path := filepath.Join(dir, "worker.sock")
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			t.Fatalf("early exit: %v", err)
		case <-ticker.C:
			info, err := os.Stat(path)
			if err == nil && info.Mode() == os.ModeSocket|0660 {
				cancel()
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("socket was not removed")
				}
				return
			}
		}
	}
}
