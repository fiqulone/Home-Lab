package database

import "regexp"

var ID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)

type Catalog struct {
	Objects   []string `json:"objects"`
	Truncated bool     `json:"truncated"`
}

type Entry struct {
	ID         string `json:"id"`
	Engine     string `json:"engine"`
	Registered bool   `json:"registered"`
	Online     *bool  `json:"online,omitempty"`
}

type Reference struct {
	Entry
	Target string `json:"target"`
}
