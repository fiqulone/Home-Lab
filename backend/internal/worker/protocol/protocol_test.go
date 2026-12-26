package protocol

import "testing"

func TestAllowlist(t *testing.T) {
	profiles := []Profile{"files", "docker", "database", "backup", "terminal", "system"}
	for _, receiver := range profiles {
		for _, requested := range profiles {
			if Allowed(receiver, Probe(requested).Packet()) != (receiver == requested) {
				t.Fatalf("incorrect scope for %s receiving %s", receiver, requested)
			}
		}
	}
	for _, packet := range []string{
		"", "HL2 files readiness files:self", "HL1 files readiness files:*",
		"HL1 files readiness system:self", "HL1 files unknown files:self",
		"HL1 files readiness files:self extra", "HL1 files readiness files:self\x00",
	} {
		if Allowed("files", []byte(packet)) {
			t.Fatalf("unexpected acceptance: %q", packet)
		}
	}
	if Allowed("other", Probe("other").Packet()) {
		t.Fatal("unknown profile accepted")
	}
}
