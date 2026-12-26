package docker

import "testing"

func TestPublished(t *testing.T) {
	raw := []byte(`{"Configured":{"80/tcp":[{"HostPort":"18080"}],"53/udp":[{"HostPort":"1053"}]},"Active":{"81/tcp":[{"HostPort":"18081"}]}}`)
	ports, err := published(raw, 1)
	if err != nil || len(ports) != 2 || ports[0] != 18080 || ports[1] != 18081 {
		t.Fatal(ports, err)
	}
	if _, err := published(raw, 2); err == nil {
		t.Fatal("partial inventory")
	}
}
