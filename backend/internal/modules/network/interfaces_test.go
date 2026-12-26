package network

import "testing"

func TestPrivate(t *testing.T) {
	for addr, want := range map[string]bool{"127.0.0.1": true, "::1": true, "192.168.0.1": true, "fd00::1": true, "::": false, "0.0.0.0": false, "203.0.113.1": false, "fe80::1%eth0": false, "::ffff:203.0.113.1": false} {
		if Private(addr) != want {
			t.Fatal(addr)
		}
	}
}
