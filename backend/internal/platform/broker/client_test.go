package broker

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"homelabs/internal/worker/protocol"
)

func TestProbe(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires non-root peer")
	}
	dir := t.TempDir()
	id := protocol.Identity{Profile: "system", WorkerUID: os.Geteuid()}
	if err := probe(t.Context(), dir, id); err == nil {
		t.Fatal("missing socket reported ready")
	}
	path := filepath.Join(dir, "worker.sock")
	listener, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	for _, reply := range []string{"HL1 ready", "HL1 denied", "HL1 ready extra"} {
		done := make(chan error, 1)
		go func() { done <- probe(t.Context(), dir, id) }()
		listener.SetDeadline(time.Now().Add(protocol.Timeout))
		conn, err := listener.AcceptUnix()
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(protocol.Timeout))
		var packet [128]byte
		n, err := conn.Read(packet[:])
		if err != nil || !protocol.Allowed(id.Profile, packet[:n]) {
			t.Fatalf("invalid probe: %v", err)
		}
		_, err = conn.Write([]byte(reply))
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := <-done; (err == nil) != (reply == "HL1 ready") {
			t.Fatalf("reply %q: %v", reply, err)
		}
	}
}
