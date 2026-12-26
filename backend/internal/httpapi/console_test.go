package httpapi

import (
	"fmt"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/modules/terminal"
	"testing"
)

type testPTY chan bool

func (t testPTY) Run(op string) bool { return op == "uid" || op == "size 24 80" }
func (t testPTY) Close()             { t <- true }

func TestConsoleCapacity(t *testing.T) {
	p := consolePool{entries: map[string]*consoleSession{}}
	for i := range 4 {
		who := sessions.Identity{ID: fmt.Sprint(i)}
		s := p.reserve(who, terminal.Target{})
		if s == nil || p.reserve(who, terminal.Target{}) != nil {
			t.Fatal("session limit")
		}
		defer s.cancel()
	}
	if p.reserve(sessions.Identity{ID: "extra"}, terminal.Target{}) != nil {
		t.Fatal("capacity")
	}
}
