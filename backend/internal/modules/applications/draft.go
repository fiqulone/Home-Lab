package applications

import (
	"encoding/json"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"homelabs/internal/modules/storage"
)

type Port struct {
	Host      int `json:"host"`
	Container int `json:"container"`
}
type Mount struct{ Volume, Target string }
type Secret struct{ Env, Ref string }
type Draft struct {
	Name     string   `json:"name"`
	Template string   `json:"template"`
	Image    string   `json:"image"`
	Digest   string   `json:"digest"`
	Ports    []Port   `json:"ports"`
	Mounts   []Mount  `json:"mounts"`
	Secrets  []Secret `json:"secrets"`
	CPU      int      `json:"cpu"`
	Memory   int      `json:"memory"`
}

type Validation struct {
	Conflicts  []Conflict `json:"conflicts,omitempty"`
	Valid      bool       `json:"valid"`
	Issues     []string   `json:"issues"`
	Deployable bool       `json:"deployable"`
}

var appName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
var destination = regexp.MustCompile(`^/data(/[a-zA-Z0-9_-]{1,48})?$`)
var alias = regexp.MustCompile(`^secret:[a-z][a-z0-9-]{0,47}$`)
var envName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,52}_(PASSWORD|TOKEN|SECRET|KEY)$`)

func (d Draft) knownImage() bool {
	var items []struct {
		ID, Status, Image, Digest string
		Architectures             []string
	}
	if json.Unmarshal(Catalog(), &items) != nil {
		return false
	}
	for _, item := range items {
		if item.Status == "observed" && (d.Template == "" || item.ID == d.Template) && item.Image == d.Image && item.Digest == d.Digest && slices.Contains(item.Architectures, runtime.GOARCH) {
			return true
		}
	}
	return false
}

func (d Draft) Validate(readable func(string) bool) Validation {
	issues := []string{}
	if !appName.MatchString(d.Name) {
		issues = append(issues, "Nama harus diawali huruf kecil, maksimal 48 karakter, hanya huruf kecil, angka dan tanda hubung.")
	}
	if !d.knownImage() {
		issues = append(issues, "Image dan digest harus sesuai katalog, template dan arsitektur server.")
	}
	if d.CPU < 100 || d.CPU > 8000 || d.Memory < 64 || d.Memory > 16384 {
		issues = append(issues, "Batas CPU 100–8000 millicore dan memori 64–16384 MiB.")
	}
	if len(d.Ports) > 4 || len(d.Mounts) > 4 || len(d.Secrets) > 8 {
		issues = append(issues, "Maksimal 4 port, 4 volume dan 8 referensi secret.")
		return Validation{Issues: issues}
	}
	hosts := map[int]bool{}
	for _, p := range d.Ports {
		if p.Host < 1024 || p.Host > 65535 || p.Host == 8443 || p.Host == 8080 || p.Container < 1 || p.Container > 65535 || hosts[p.Host] {
			issues = append(issues, "Port tidak valid, dicadangkan untuk panel atau duplikat.")
			break
		}
		hosts[p.Host] = true
	}
	targets := map[string]bool{}
	for _, m := range d.Mounts {
		if !storage.UUID.MatchString(m.Volume) || len(m.Volume) > 64 || !destination.MatchString(m.Target) || targets[m.Target] || len(d.Mounts) > 1 && m.Target == "/data" || !readable(m.Volume) {
			issues = append(issues, "Periksa izin dan status volume. Tujuan harus /data atau /data/nama tanpa tumpang tindih.")
			break
		}
		targets[m.Target] = true
	}
	keys := map[string]bool{}
	for _, s := range d.Secrets {
		if !envName.MatchString(s.Env) || strings.HasPrefix(s.Env, "LD_") || keys[s.Env] || !alias.MatchString(s.Ref) {
			issues = append(issues, "Gunakan variabel unik berakhiran _PASSWORD, _TOKEN, _SECRET atau _KEY dan referensi secret:nama.")
			break
		}
		keys[s.Env] = true
	}
	return Validation{Valid: len(issues) == 0, Issues: issues}
}
