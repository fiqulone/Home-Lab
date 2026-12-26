package sessions

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
)

var ErrForbidden = errors.New("access outside permitted scope")
var resourceID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.:-]{0,127}$`)

type Permission struct {
	Kind   string
	ID     string
	Object string
	Action string
}

func (p Permission) allowed(role string) bool {
	if role != "viewer" && role != "operator" && role != "administrator" {
		return false
	}
	if p.Kind == "jobs" || p.Kind == "metrics" {
		return p.ID == "" && p.Object == "" && p.Action == "read"
	}
	if !resourceID.MatchString(p.ID) || (p.Kind != "database_object" && p.Object != "") {
		return false
	}
	if p.Kind == "database_object" && !resourceID.MatchString(p.Object) {
		return false
	}
	switch p.Action {
	case "read":
		return p.Kind == "job" || p.Kind == "volume" || p.Kind == "database" ||
			p.Kind == "database_object" || p.Kind == "application" || p.Kind == "container"
	case "download":
		return p.Kind == "volume"
	case "cancel":
		return p.Kind == "job" && role != "viewer"
	case "upload":
		return p.Kind == "volume" && role != "viewer"
	case "operate":
		return (p.Kind == "application" || p.Kind == "container") && role != "viewer"
	case "connect":
		return p.Kind == "terminal" && role != "viewer"
	case "manage":
		return role == "administrator" && (p.Kind == "volume" || p.Kind == "database" || p.Kind == "application")
	}
	return false
}

func (s *Service) Authorize(ctx context.Context, token string, p Permission) (Identity, error) {
	var who Identity
	err := s.store.Transaction(ctx, func(tx *sql.Tx) error {
		var err error
		who, err = s.AuthorizeTx(ctx, tx, token, p)
		return err
	})
	if err != nil {
		return Identity{}, err
	}
	return who, nil
}

func (s *Service) AuthorizeTx(ctx context.Context, tx *sql.Tx, token string, p Permission) (Identity, error) {
	now := s.now()
	who, err := lookup(ctx, tx, token, now)
	if err != nil {
		return Identity{}, err
	}
	if !p.allowed(who.Role) {
		return Identity{}, ErrForbidden
	}
	if p.Kind == "jobs" || p.Kind == "metrics" {
		return who, nil
	}
	if p.Kind == "job" {
		var owned bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM jobs WHERE id=? AND actor=?)", p.ID, who.UserID).Scan(&owned)
		if err != nil {
			return Identity{}, err
		}
		if !owned {
			return Identity{}, sql.ErrNoRows
		}
		return who, nil
	}
	if p.Action == "manage" || p.Action == "connect" {
		var recent bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=?
			AND reauthenticated_at>? AND reauthenticated_at<=?)`, who.ID, now.Add(-5*time.Minute).Unix(), now.Unix()).Scan(&recent)
		if err != nil {
			return Identity{}, err
		}
		if !recent {
			return Identity{}, ErrForbidden
		}
	}
	check := func(kind, object, action string) error {
		var granted bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resource_grants WHERE user_id=?
			AND kind=? AND resource_id=? AND object_id=? AND action=? AND expires_at>?)`,
			who.UserID, kind, p.ID, object, action, now.Unix()).Scan(&granted)
		if err != nil {
			return err
		}
		if !granted {
			return ErrForbidden
		}
		return nil
	}
	if p.Kind == "database_object" {
		if err := check("database", "", "read"); err != nil {
			return Identity{}, err
		}
	}
	if err := check(p.Kind, p.Object, p.Action); err != nil {
		return Identity{}, err
	}
	return who, nil
}
