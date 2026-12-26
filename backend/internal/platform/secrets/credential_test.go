package secrets

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestServiceACL(t *testing.T) {
	acl := binary.LittleEndian.AppendUint32(nil, 2)
	for _, entry := range [][3]uint32{{1, 4, 0xffffffff}, {2, 4, 995}, {4, 0, 0xffffffff}, {16, 4, 0xffffffff}, {32, 0, 0xffffffff}} {
		acl = binary.LittleEndian.AppendUint16(acl, uint16(entry[0]))
		acl = binary.LittleEndian.AppendUint16(acl, uint16(entry[1]))
		acl = binary.LittleEndian.AppendUint32(acl, entry[2])
	}
	if !serviceACL(acl, 995) || serviceACL(acl, 994) || serviceACL(acl[:36], 995) {
		t.Fatal("service identity")
	}
	for _, offset := range []int{22, 38} {
		acl[offset] = 4
		if serviceACL(acl, 995) {
			t.Fatal("additional read permission")
		}
		acl[offset] = 0
	}
}

func TestPrivateCredential(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CREDENTIALS_DIRECTORY", dir)
	path := filepath.Join(dir, "sample")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	if data, err := ReadCredential("sample", 6); err != nil || string(data) != "sample" {
		t.Fatal("owner access")
	}
	if _, err := ReadCredential("sample", 5); err == nil {
		t.Fatal("oversize")
	}
	if err := os.Chmod(path, 0440); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCredential("sample", 6); err == nil {
		t.Fatal("group access")
	}
}
