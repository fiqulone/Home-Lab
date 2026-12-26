package home

import (
	"context"
	"database/sql"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Kit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

var localHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+home\.arpa$`)

func SafeURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Host == u.Hostname() && localHost.MatchString(u.Hostname()) &&
		u.Hostname() != "homelabs.home.arpa" && u.RawQuery == "" && u.Fragment == "" && u.RawPath == "" && !strings.ContainsAny(raw, `\\%?#`)
}

func Online(ctx context.Context, tx *sql.Tx, user string, now time.Time) ([]Kit, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.name,a.url FROM application_inventory a JOIN resource_grants g
		ON g.resource_id=a.id AND g.kind='application' AND g.action='read' AND g.user_id=? AND g.expires_at>?
		WHERE a.online=1 AND a.checked_at>? AND a.checked_at<=? ORDER BY a.name,a.id LIMIT 100`, user, now.Unix(), now.Unix()-60, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Kit{}
	for rows.Next() {
		var k Kit
		if err := rows.Scan(&k.ID, &k.Name, &k.URL); err != nil {
			return nil, err
		}
		if SafeURL(k.URL) {
			items = append(items, k)
		}
	}
	return items, rows.Err()
}
