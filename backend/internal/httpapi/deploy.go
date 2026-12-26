package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"homelabs/internal/modules/applications"
	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/sessions"
)

func deployRoute(r *http.Request) string {
	if r.Method == "GET" {
		if r.URL.Path == "/lab/capsules" {
			return "containers"
		}
		if path, ok := strings.CutPrefix(r.URL.Path, "/lab/capsules/"); ok {
			id, suffix, slash := strings.Cut(path, "/")
			if applications.ValidName(id) {
				if !slash {
					return "inspect"
				}
				if suffix == "logs" {
					return "logs"
				}
			}
		}
	}
	if r.Method == "GET" && r.URL.Path == "/lab/kits/installed" {
		return "list"
	}
	if r.Method != "POST" {
		return ""
	}
	if r.URL.Path == "/lab/build/runs" {
		return "install"
	}
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) != 5 || parts[1] != "lab" || !applications.ValidName(parts[3]) {
		return ""
	}
	if parts[2] == "kits" && parts[4] == "redeploy" {
		return "redeploy"
	}
	if parts[2] == "capsules" && parts[4] == "actions" {
		return "actions"
	}
	return ""
}

func serveDeploy(w http.ResponseWriter, r *http.Request, s *sessions.Service, q *jobs.Service, token, route string) {
	ctx := r.Context()
	who, err := s.Current(ctx, token)
	if err != nil {
		accessError(w, err)
		return
	}
	if who.Role != "administrator" {
		accessError(w, sessions.ErrForbidden)
		return
	}
	send := func(value any) { json.NewEncoder(w).Encode(map[string]any{"data": value}) }
	if route == "containers" || route == "inspect" || route == "logs" {
		read := func(name string) error {
			_, err := s.Authorize(ctx, token, sessions.Permission{Kind: "container", ID: name, Action: "read"})
			return err
		}
		if route == "containers" {
			list, err := applications.Exchange(ctx, applications.Operation{Action: "list"}, nil)
			if err != nil {
				accessError(w, err)
				return
			}
			items := []applications.Installed{}
			for _, item := range list {
				if read(item.Draft.Name) == nil {
					item.Previous = nil
					item.URL = ""
					items = append(items, item)
				}
			}
			send(items)
			return
		}
		name := strings.Split(r.URL.Path, "/")[3]
		if err := read(name); err != nil {
			accessError(w, err)
			return
		}
		items, err := applications.Exchange(ctx, applications.Operation{Action: route, Draft: applications.Draft{Name: name}}, nil)
		if err != nil || len(items) != 1 || items[0].Draft.Name != name {
			failure(w, 503, "UNAVAILABLE", "Container tidak tersedia")
			return
		}
		if err = read(name); err != nil {
			accessError(w, err)
			return
		}
		if route == "logs" {
			send(map[string]any{"revision": items[0].Revision, "logs": items[0].Logs})
			return
		}
		send(items[0])
		return
	}
	if route == "list" {
		latest, err := q.Latest(ctx, who.UserID)
		if err != nil {
			accessError(w, err)
			return
		}
		list, e := applications.Exchange(ctx, applications.Operation{Action: "list"}, nil)
		items := []applications.Installed{}
		for _, item := range list {
			if _, err := s.Authorize(ctx, token, sessions.Permission{Kind: "application", ID: item.Draft.Name, Action: "read"}); err == nil {
				items = append(items, item)
			}
		}
		send(map[string]any{"items": items, "latest": latest, "available": e == nil})
		return
	}
	var op applications.Operation
	if !decode(w, r, &op) {
		return
	}
	match := route == "install" && op.Action == "install" || route == "redeploy" && (op.Action == "redeploy" || op.Action == "rollback") || route == "actions" && (op.Action == "start" || op.Action == "stop" || op.Action == "restart" || op.Action == "remove" || op.Action == "purge")
	if !match || !op.Valid() || route != "install" && strings.Split(r.URL.Path, "/")[3] != op.Draft.Name {
		failure(w, 422, "INVALID_INPUT", "Profil aplikasi tidak valid")
		return
	}
	j, err := q.Deploy(ctx, op, r.Header.Get("Idempotency-Key"), func(tx *sql.Tx) (string, string, error) {
		id, err := s.AuthorizeTx(ctx, tx, token, sessions.Permission{Kind: "application", ID: op.Draft.Name, Action: "manage"})
		return id.UserID, id.ID, err
	})
	if err != nil {
		accessError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	send(struct {
		jobs.Job
		JobID string `json:"jobId"`
	}{j, j.ID})
}
