package applications

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestCatalog(t *testing.T) {
	var items []struct {
		ID, Name, Category, Status, Image, Version, Digest, Registry string
		Architectures                                                []string
		Sources                                                      []struct{ URL string }
	}
	if err := json.Unmarshal(Catalog(), &items); err != nil || len(items) != 27 {
		t.Fatal(len(items), err)
	}
	counts := map[string]int{"Media": 2, "Berkas": 4, "Jaringan": 8, "Unduhan": 3, "Database": 8, "Rumah": 1, "Keamanan": 1}
	seen := map[string]bool{}
	digest := regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	for _, item := range items {
		counts[item.Category]--
		if item.ID == "" || item.Name == "" || seen[item.ID] || counts[item.Category] < 0 {
			t.Fatal(item.ID)
		}
		seen[item.ID] = true
		for _, source := range item.Sources {
			if !strings.HasPrefix(source.URL, "https://github.com/") {
				t.Fatal(source.URL)
			}
		}
		switch item.Status {
		case "observed":
			repo, ok := strings.CutPrefix(item.Image, "docker.io/")
			if !ok || item.Version == "" || item.Version == "latest" || !digest.MatchString(item.Digest) || len(item.Architectures) == 0 || item.Registry != "https://hub.docker.com/v2/repositories/"+repo+"/tags/"+item.Version {
				t.Fatal(item.ID)
			}
		case "unresolved":
			if item.Image+item.Version+item.Digest+item.Registry != "" {
				t.Fatal(item.ID)
			}
		default:
			t.Fatal(item.Status)
		}
	}
}
