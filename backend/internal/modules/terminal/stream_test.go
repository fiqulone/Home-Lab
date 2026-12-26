package terminal

import "testing"

func TestDiagnosticProtocol(t *testing.T) {
	for _, op := range []string{"host", "sh", "/bin/sh", "uid\n", "size 7 20", "size 24 241", "size 80 240 extra", "size 08 20", "size 8 20\n", "exit", ""} {
		if Result(op) != "" {
			t.Fatal("unexpected diagnostic", op)
		}
	}
	for op, want := range map[string]string{"uid": "33", "pwd": "/data", "tty": "PTY", "size 8 20": "8 20", "size 80 240": "80 240"} {
		if Result(op) != want {
			t.Fatal(op)
		}
	}
}
