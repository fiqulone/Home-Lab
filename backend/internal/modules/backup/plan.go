package backup

import (
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
)

var RunID = regexp.MustCompile(`^[a-z2-7]{26}$`)

type Plan struct {
	Repository string `json:"repository"`
	Source     string `json:"source"`
	Period     string `json:"period"`
	Zone       string `json:"zone"`
	Hour       int    `json:"hour"`
	Days       int    `json:"days"`
	RPO        int    `json:"rpoHours"`
	RTO        int    `json:"rtoHours"`
	Paused     bool   `json:"paused"`
}

func (p Plan) Next(now time.Time) (int64, bool) {
	if !ID.MatchString(p.Repository) || !ID.MatchString(p.Source) || p.Hour < 0 || p.Hour > 23 || p.Days < 1 || p.Days > 3650 || p.RTO < 1 || p.RTO > 8760 || p.RPO < 24 || p.RPO > 8760 || p.Period != "daily" && p.Period != "weekly" || p.Period == "weekly" && p.RPO < 168 || p.Zone == "" || p.Zone == "Local" || len(p.Zone) > 64 || strings.Contains(p.Zone, "..") {
		return 0, false
	}
	zone, err := time.LoadLocation(p.Zone)
	if err != nil {
		return 0, false
	}
	if p.Paused {
		return 0, true
	}
	local := now.In(zone)
	for i := 0; i <= 14; i++ {
		day := local.AddDate(0, 0, i)
		at := time.Date(day.Year(), day.Month(), day.Day(), p.Hour, 0, 0, 0, zone)
		if at.After(now) && at.Hour() == p.Hour && (p.Period == "daily" || at.Weekday() == time.Monday) {
			return at.Unix(), true
		}
	}
	return 0, false
}

type Evidence struct {
	LocalCopy bool   `json:"localCopy,omitempty"`
	Version   string `json:"version,omitempty"`
	Digest    string `json:"sha256,omitempty"`
	Until     int64  `json:"lockedUntil,omitempty"`
	Size      int64  `json:"bytes,omitempty"`
}

type Task struct {
	Local                                               bool
	ID, Operation, Repository, Target, Source, Snapshot string
	Days                                                int
	Evidence                                            Evidence
}

func (t Task) Valid() bool {
	if !RunID.MatchString(t.ID) || !ID.MatchString(t.Source) || !ID.MatchString(t.Repository) || len(t.Target) != 64 || t.Days < 1 || t.Days > 3650 {
		return false
	}
	if t.Operation == "backup" {
		return !t.Local && t.Snapshot == t.ID && t.Evidence == (Evidence{})
	}
	return (!t.Local || t.Evidence.LocalCopy) && (t.Operation == "review" || t.Operation == "stage") && RunID.MatchString(t.Snapshot) && len(t.Evidence.Digest) == 64 && len(t.Evidence.Version) > 0 && len(t.Evidence.Version) <= 1024
}
