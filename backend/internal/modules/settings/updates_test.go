package settings

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdates(t *testing.T) {
	dir := t.TempDir()
	const now = 1800000000
	check := func(current, expected string) {
		t.Helper()
		got := inspect(dir, current, now)
		if got.Status != expected || (got.Release == nil) != (expected == "invalid" || expected == "unconfigured") {
			t.Fatal(current, got.Status, expected)
		}
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check("v1.0.0", "unconfigured")
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	write("publisher.pem", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	check("v1.0.0", "invalid")
	sign := func(version string, until int64) {
		data, err := json.Marshal(Release{Version: version, Manifest: strings.Repeat("a", 64), Expires: until})
		if err != nil {
			t.Fatal(err)
		}
		write("release.json", data)
		write("release.json.sig", ed25519.Sign(key, data))
	}
	sign("v1.10.0", now+3600)
	check("v1.9.9", "available")
	check("v1.10.0", "current")
	check("v2.0.0", "ahead")
	check("(devel)", "unknown")
	write("release.json.sig", make([]byte, 64))
	check("v1.0.0", "invalid")
	sign("v1.10.0", now)
	check("v1.0.0", "invalid")
	sign("v2.01.0", now+600)
	check("v1.0.0", "invalid")
}
