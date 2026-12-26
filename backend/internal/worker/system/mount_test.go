package system

import (
	"encoding/binary"
	"testing"
)

func TestCleanExt4(t *testing.T) {
	const id = "abababab-abab-abab-abab-abababababab"
	b := make([]byte, 1024)
	binary.LittleEndian.PutUint16(b[56:], 0xef53)
	b[58] = 1
	for i := 104; i < 120; i++ {
		b[i] = 0xab
	}
	if !cleanExt4(b, id) || cleanExt4(b[:512], id) || cleanExt4(b, "wrong") {
		t.Fatal("unexpected superblock result")
	}
	b[96] = 4
	if cleanExt4(b, id) {
		t.Fatal("journal replay required")
	}
	b[96], b[58] = 0, 3
	if cleanExt4(b, id) {
		t.Fatal("filesystem errors ignored")
	}
}
