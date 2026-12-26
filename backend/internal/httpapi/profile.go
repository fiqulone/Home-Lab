package httpapi

import (
	"encoding/json"
	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/applications"
	"homelabs/internal/modules/network"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/modules/settings"
	"net/http"
)

func profileRoute(route string) bool {
	switch route {
	case "GET /lab/links/status", "GET /lab/links/interfaces", "PATCH /lab/links/interfaces", "GET /lab/controls", "PATCH /lab/controls", "GET /lab/controls/updates":
		return true
	}
	return false
}
func serveProfile(w http.ResponseWriter, r *http.Request, s *sessions.Service, g *middleware.Guard, token string) {
	ctx := r.Context()
	who, err := s.Current(ctx, token)
	if err != nil {
		accessError(w, err)
		return
	}
	if who.Role != "administrator" || r.Method == "PATCH" && !g.ValidCSRF(r, token) {
		accessError(w, sessions.ErrForbidden)
		return
	}
	var data any
	switch r.URL.Path {
	case "/lab/controls/updates":
		data = settings.Updates()
	case "/lab/links/status":
		ports, ok := applications.PublishedPorts(ctx)
		data = map[string]any{"ports": ports, "available": ok, "origin": middleware.Origin, "access": "loopback"}
	case "/lab/links/interfaces":
		var choice *settings.Selection
		if r.Method == "PATCH" {
			choice = new(settings.Selection)
			if !decode(w, r, choice) {
				return
			}
		}
		items, e := network.Interfaces()
		if e != nil {
			accessError(w, e)
			return
		}
		p, name, e := s.Profile(ctx, token, nil, choice, items)
		err = e
		data = map[string]any{"items": items, "name": name, "revision": p.Revision, "active": network.Allowed(name, items)}
	case "/lab/controls":
		var input *settings.Preferences
		if r.Method == "PATCH" {
			input = new(settings.Preferences)
			if !decode(w, r, input) {
				return
			}
		}
		p, _, e := s.Profile(ctx, token, input, nil, nil)
		if e != nil {
			accessError(w, e)
			return
		}
		data, err = settings.Describe(p)
	}
	if err != nil {
		accessError(w, err)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"data": data})
}
