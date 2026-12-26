package settings

import (
	"os"
	"regexp"
	"slices"
)

type Preferences struct {
	Alias    string `json:"alias"`
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
	Revision int64  `json:"revision"`
}
type Selection struct {
	Name     string `json:"name"`
	Revision int64  `json:"revision"`
}

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func (p Preferences) Valid() bool {
	return label.MatchString(p.Alias) && (p.Locale == "id-ID" || p.Locale == "en-US") && slices.Contains([]string{"UTC", "Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura"}, p.Timezone)
}
func Describe(p Preferences) (any, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	return map[string]any{"preferences": p, "hostname": hostname, "version": version(), "debug": false, "devLab": false}, nil
}
