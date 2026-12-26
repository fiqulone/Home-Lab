package monitor

import (
	"strings"
	"testing"
	"time"
)

func TestMeasurements(t *testing.T) {
	a := cpu(strings.NewReader("cpu 10 0 10 80 0 0 0 0 7 0"))
	b := cpu(strings.NewReader("cpu 30 0 15 150 5 0 0 0 8 0"))
	if v := percent(a, b); v == nil || *v != 25 || percent(b, a) != nil || percent(a, a) != nil {
		t.Fatal("invalid delta")
	}
	m := memory(strings.NewReader("MemTotal: 100 kB\nMemFree: 5 kB\nMemAvailable: 20 kB\n"))
	if m == nil || m.Used != 81920 || m.Total != 102400 || memory(strings.NewReader("MemTotal: 1 kB")) != nil {
		t.Fatal("invalid memory")
	}
}

func TestHistory(t *testing.T) {
	p := New(t.TempDir())
	p.history = []Snapshot{{At: time.Now().Add(-time.Minute)}}
	s := p.Sample()
	if len(s) != 1 || s[0].CPU != nil || s[0].Storage == nil || len(p.Sample()) != 1 {
		t.Fatal("invalid sampling")
	}
	if New("").Sample()[0].Storage != nil {
		t.Fatal("unexpected storage")
	}
}
