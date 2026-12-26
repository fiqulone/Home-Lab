package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/sessions"
)

func serveJobs(w http.ResponseWriter, r *http.Request, service *sessions.Service, queue *jobs.Service, token string) {
	ctx := r.Context()
	path := strings.TrimPrefix(r.URL.Path, "/lab/runs")
	id, suffix, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	p := sessions.Permission{Kind: "job", ID: id, Action: "read"}
	switch {
	case path == "" && r.Method == "GET":
		p.Kind = "jobs"
	case id != "" && path == "/"+id+"/cancel" && r.Method == "POST":
		p.Action = "cancel"
	case id != "" && (path == "/"+id || path == "/"+id+"/signals") && r.Method == "GET":
	default:
		failure(w, 404, "NOT_FOUND", "Endpoint tidak ditemukan")
		return
	}
	if p.Action == "cancel" {
		err := queue.CancelAuthorized(ctx, id, func(tx *sql.Tx) (string, error) {
			who, err := service.AuthorizeTx(ctx, tx, token, p)
			return who.UserID, err
		})
		if err != nil {
			accessError(w, err)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"id": id, "state": "cancelled"}})
		return
	}
	who, err := service.Authorize(ctx, token, p)
	if err != nil {
		accessError(w, err)
		return
	}
	var data any
	switch {
	case p.Kind == "jobs":
		data, err = queue.List(ctx, who.UserID)
	case suffix == "signals":
		stream, cancel := service.Watch(ctx, token, p)
		defer cancel()
		queue.Stream(w, r.WithContext(stream), who.UserID, id, func(ctx context.Context, actor, resource string) bool {
			current, err := service.Authorize(ctx, token, p)
			return err == nil && current.UserID == actor && resource == p.ID
		})
		return
	default:
		data, err = queue.Get(ctx, who.UserID, id)
	}
	if err != nil {
		accessError(w, err)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"data": data})
}
