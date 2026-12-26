package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"homelabs/internal/modules/backup"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/platform/broker"
)

func archiveRoute(r *http.Request) (string, string) {
	path, ok := strings.CutPrefix(r.URL.Path, "/lab/archive/")
	if !ok {
		return "", ""
	}
	switch r.Method + " " + path {
	case "GET schedules", "GET snapshots", "POST schedules", "POST runs", "POST restore-runs", "GET guard", "POST guard":
		return path, ""
	}
	kind, id, ok := strings.Cut(path, "/")
	if ok && (kind == "snapshots" && r.Method == "GET" && backup.RunID.MatchString(id) || kind == "schedules" && r.Method == "PATCH" && backup.ID.MatchString(id)) {
		return kind, id
	}
	return "", ""
}

func serveArchive(w http.ResponseWriter, r *http.Request, s *sessions.Service, token, kind, id string) {
	ctx := r.Context()
	var data any
	var err error
	switch {
	case kind == "guard":
		var input *sessions.GuardInput
		if r.Method == "POST" {
			input = new(sessions.GuardInput)
			if !decode(w, r, input) {
				return
			}
		}
		data, err = s.Guard(ctx, token, input)
	case r.Method == "GET":
		data, err = s.ArchiveList(ctx, token, id, kind == "schedules")
	case kind == "schedules":
		var p backup.Plan
		if !decode(w, r, &p) {
			return
		}
		err = s.SavePlan(ctx, token, id, p)
		data = p
	default:
		var in sessions.ArchiveInput
		if !decode(w, r, &in) {
			return
		}
		if (kind == "runs") != (in.Phase == "") {
			failure(w, 422, "INVALID_INPUT", "Fase tidak sesuai")
			return
		}
		data, err = s.RunArchive(ctx, token, r.Header.Get("Idempotency-Key"), in, broker.Snapshot)
	}
	if err != nil {
		accessError(w, err)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"data": data})
}
