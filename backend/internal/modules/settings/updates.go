package settings

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

var BuildVersion string
var stable = regexp.MustCompile(`^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)
var checksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Release struct {
	Version  string `json:"version"`
	Notes    string `json:"notes"`
	Manifest string `json:"manifestSHA256"`
	Expires  int64  `json:"expiresAt"`
}

type Update struct {
	Current string   `json:"current"`
	Status  string   `json:"status"`
	Checked int64    `json:"checkedAt"`
	Release *Release `json:"release,omitempty"`
}

func version() string {
	if stable.MatchString(BuildVersion) {
		return BuildVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func Updates() Update {
	return inspect("/etc/homelabs/releases", version(), time.Now().Unix())
}

func readSmall(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 8192 {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8193))
	if len(data) > 8192 {
		return nil, os.ErrInvalid
	}
	return data, err
}

func inspect(dir, current string, now int64) Update {
	out := Update{Current: current, Checked: now, Status: "invalid"}
	key, err := readSmall(filepath.Join(dir, "publisher.pem"))
	if errors.Is(err, os.ErrNotExist) {
		out.Status = "unconfigured"
		return out
	}
	if err != nil {
		return out
	}
	block, rest := pem.Decode(key)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return out
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	pub, ok := parsed.(ed25519.PublicKey)
	if err != nil || !ok {
		return out
	}
	raw, err := readSmall(filepath.Join(dir, "release.json"))
	if err != nil {
		return out
	}
	sig, err := readSmall(filepath.Join(dir, "release.json.sig"))
	if err != nil || !ed25519.Verify(pub, raw, sig) {
		return out
	}
	var release Release
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&release) != nil || decoder.Decode(new(any)) != io.EOF ||
		!stable.MatchString(release.Version) || !checksum.MatchString(release.Manifest) ||
		release.Expires <= now || release.Expires > now+30*86400 || len(release.Notes) > 4096 {
		return out
	}
	out.Release = &release
	out.Status = "unknown"
	if !stable.MatchString(current) {
		return out
	}
	out.Status = "current"
	local := strings.Split(current[1:], ".")
	for i, part := range strings.Split(release.Version[1:], ".") {
		a, _ := strconv.Atoi(local[i])
		b, _ := strconv.Atoi(part)
		if b > a {
			out.Status = "available"
			break
		}
		if b < a {
			out.Status = "ahead"
			break
		}
	}
	return out
}
