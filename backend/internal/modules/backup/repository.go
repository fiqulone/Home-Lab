package backup

import "regexp"

var ID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

type Repository struct {
	ID         string `json:"id"`
	Days       int    `json:"minimumDays"`
	Registered bool   `json:"registered"`
	Checked    int64  `json:"checkedAt,omitempty"`
	Until      int64  `json:"lockedUntil,omitempty"`
	Bytes      int64  `json:"verifiedBytes,omitempty"`
}

type Reference struct {
	Source  string `json:"source"`
	Version string `json:"-"`
	Repository
	Target string `json:"target"`
}
