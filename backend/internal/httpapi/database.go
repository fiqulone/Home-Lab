package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"homelabs/internal/modules/database"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/platform/broker"
)

func databaseRoute(r *http.Request) (database.Request, bool) {
	path, ok := strings.CutPrefix(r.URL.Path, "/lab/vaults/")
	id, op, _ := strings.Cut(path, "/")
	if !ok || !database.ID.MatchString(id) {
		return database.Request{}, false
	}
	switch r.Method + " " + op {
	case "GET catalog", "GET rows", "POST query", "POST export", "POST create", "POST insert", "POST credentials/reveal", "POST credentials/rotate", "POST backup", "POST restore":
		return database.Request{Action: op, ID: id}, true
	}
	return database.Request{}, false
}

func serveDatabase(w http.ResponseWriter, r *http.Request, s *sessions.Service, token string, op database.Request) {
	if r.Method == "POST" {
		if !decode(w, r, &op.Input) {
			return
		}
	} else if op.Action == "rows" {
		op.Object = r.Header.Get("X-HL-Object")
		op.Name = r.Header.Get("X-HL-Database")
	}
	result, err := s.DatabaseOperation(r.Context(), token, r.Header.Get("Idempotency-Key"), op, broker.Database)
	if err != nil {
		accessError(w, err)
		return
	}
	if op.Action == "export" {
		w.Header().Set("Content-Disposition", `attachment; filename="records.json"`)
		json.NewEncoder(w).Encode(result.Rows)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"data": result})
}
