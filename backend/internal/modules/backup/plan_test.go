package backup

import (
	"testing"
	"time"
)

func TestPlanClock(t *testing.T) {
	now := time.Date(2026, 12, 26, 19, 30, 0, 0, time.UTC)
	p := Plan{Repository: "safe", Source: "notes", Period: "weekly", Zone: "Asia/Jakarta", Hour: 2, Days: 30, RPO: 168, RTO: 2}
	if due, ok := p.Next(now); !ok || due != time.Date(2026, 12, 27, 19, 0, 0, 0, time.UTC).Unix() {
		t.Fatal("weekly schedule", due)
	}
	p.Paused = true
	if due, ok := p.Next(now); !ok || due != 0 {
		t.Fatal("pause")
	}
	p.RPO = 24
	if _, ok := p.Next(now); ok {
		t.Fatal("weekly RPO")
	}
	p.Period = "daily"
	p.Paused = false
	p.Zone = "Unknown/City"
	if _, ok := p.Next(now); ok {
		t.Fatal("unknown timezone")
	}
}
