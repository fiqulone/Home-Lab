package applications

import (
	"errors"
	"net"
	"syscall"
	"testing"
)

func TestPortConflicts(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	n := listener.Addr().(*net.TCPAddr).Port
	got, err := conflicts([]Port{{n, 80}, {8443, 443}, {16543, 5432}}, map[int]bool{16543: true})
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	seen := map[int]bool{n: true, 16543: true, 8443: true, 0: true}
	for i, c := range got {
		if c.Index != i || seen[c.Suggestion] {
			t.Fatal(got)
		}
		seen[c.Suggestion] = true
	}
	p := got[0].Suggestion
	ports := []Port{{p, 80}}
	if err := RecheckBindings(ports); err != nil {
		t.Fatal(err)
	}
	fd, err := bindPort(p)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if !errors.Is(RecheckBindings(ports), syscall.EADDRINUSE) {
		t.Fatal("late conflict missed")
	}
}

func TestConcurrentBind(t *testing.T) {
	fd, err := bindPort(0)
	if err != nil {
		t.Fatal(err)
	}
	addr, err := syscall.Getsockname(fd)
	syscall.Close(fd)
	if err != nil {
		t.Fatal(err)
	}
	port := addr.(*syscall.SockaddrInet4).Port
	start := make(chan struct{})
	results := make(chan error, 8)
	for range 8 {
		go func() {
			<-start
			socket, err := bindPort(port)
			if err == nil {
				t.Cleanup(func() { syscall.Close(socket) })
			}
			results <- err
		}()
	}
	close(start)
	winners := 0
	for range 8 {
		err := <-results
		if err == nil {
			winners++
		} else if !errors.Is(err, syscall.EADDRINUSE) {
			t.Error(err)
		}
	}
	if winners != 1 {
		t.Fatalf("successful binds: %d", winners)
	}
}
