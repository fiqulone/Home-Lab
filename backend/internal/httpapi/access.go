package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"homelabs/internal/platform/broker"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/applications"
	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/backup"
	"homelabs/internal/modules/database"
	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/monitor"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/modules/storage"
	"homelabs/internal/modules/terminal"
)

const (
	panelHost       = middleware.Host
	sessionCookie   = "__Host-session"
	challengeCookie = "__Host-challenge"
)

func writeCookie(w http.ResponseWriter, name, token string, ttl time.Duration) {
	age := int(ttl.Seconds())
	if token == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: token, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

func readCookie(r *http.Request, name string) string {
	values := r.CookiesNamed(name)
	if len(values) != 1 {
		return ""
	}
	return values[0].Value
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && kind == "application/json" && len(r.Header.Values("Content-Type")) == 1 {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		defer clear(body)
		if err != nil {
			failure(w, 413, "TOO_LARGE", "Permintaan terlalu besar")
			return false
		}
		body = bytes.TrimSpace(body)
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if len(body) > 0 && body[0] == '{' && decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF {
			return true
		}
	}
	failure(w, 422, "INVALID_INPUT", "Permintaan tidak valid")
	return false
}

func accessError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sessions.ErrProfile):
		failure(w, 422, "INVALID_INPUT", "Konfigurasi tidak valid")
	case errors.Is(err, sessions.ErrRevision):
		failure(w, 409, "CONFLICT", "Muat ulang konfigurasi")
	case errors.Is(err, sessions.ErrVolume):
		failure(w, 409, "VOLUME_CONFLICT", "Volume tidak dapat didaftarkan atau dilepas")
	case errors.Is(err, sql.ErrNoRows):
		failure(w, 404, "NOT_FOUND", "Objek tidak ditemukan")
	case errors.Is(err, sessions.ErrForbidden):
		failure(w, 403, "FORBIDDEN", "Akses ditolak")
	case errors.Is(err, jobs.ErrConflict):
		failure(w, 409, "CONFLICT", "Status job tidak sesuai")
	case errors.Is(err, auth.ErrLimited):
		var delay auth.Backoff
		if errors.As(err, &delay) {
			w.Header().Set("Retry-After", strconv.FormatInt(delay.Seconds, 10))
		}
		failure(w, 429, "RATE_LIMITED", "Coba lagi nanti")
	case errors.Is(err, auth.ErrDenied):
		failure(w, 401, "DENIED", "Autentikasi gagal")
	default:
		failure(w, 503, "UNAVAILABLE", "Layanan belum tersedia")
	}
}

func Access(service *sessions.Service, queue *jobs.Service, state string) http.Handler {
	return accessWithConsole(service, queue, state, &consolePool{entries: map[string]*consoleSession{}, inventory: terminal.Inventory, connect: terminal.Connect})
}

func accessWithConsole(service *sessions.Service, queue *jobs.Service, state string, consoles *consolePool) http.Handler {
	var setup *sessions.Setup
	if service != nil {
		setup = service.WebSetup(state)
	}
	pulse := monitor.New(state)
	streams := make(chan struct{}, 16)
	guard := middleware.NewGuard()
	slots := make(chan struct{}, 64)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		middleware.Headers(w)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		ip, ok := guard.Peer(r)
		if !ok {
			failure(w, 403, "FORBIDDEN", "Akses ditolak")
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			failure(w, 503, "UNAVAILABLE", "Layanan sibuk")
			return
		}
		ctx := r.Context()
		token := readCookie(r, sessionCookie)
		route := r.Method + " " + r.URL.Path
		if !knownRoute(r, route) {
			failure(w, 404, "NOT_FOUND", "Endpoint tidak ditemukan")
			return
		}
		if consoleRoute(r) {
			consoles.serve(w, r, guard, service, token)
			return
		}
		if r.Header.Get("Upgrade") != "" || r.Header.Get("Content-Encoding") != "" {
			failure(w, 403, "FORBIDDEN", "Akses ditolak")
			return
		}
		if id, op, ok := fileRoute(r); ok {
			serveFile(w, r, guard, service, token, id, op)
			return
		}
		if r.ContentLength > 4096 {
			failure(w, 413, "TOO_LARGE", "Permintaan terlalu besar")
			return
		}
		if r.Method == "GET" && r.ContentLength != 0 {
			failure(w, 422, "INVALID_INPUT", "Permintaan tidak valid")
			return
		}
		if setup != nil && strings.HasPrefix(r.URL.Path, "/lab/access/setup") {
			serveSetup(w, r, guard, setup)
			return
		}
		if profileRoute(route) {
			serveProfile(w, r, service, guard, token)
			return
		}
		if kind, id := archiveRoute(r); kind != "" {
			if r.Method != "GET" && !guard.ValidCSRF(r, token) {
				failure(w, 403, "FORBIDDEN", "Akses ditolak")
				return
			}
			serveArchive(w, r, service, token, kind, id)
			return
		}
		if r.Method != "GET" && route != "POST /lab/access/login" && route != "POST /lab/access/mfa/verify" {
			if !guard.ValidCSRF(r, token) {
				failure(w, 403, "FORBIDDEN", "Akses ditolak")
				return
			}
			if id := archiveVerify(r); id != "" || route == "POST /lab/archive/repositories" {
				register := id == ""
				if register {
					var in struct{ ID string }
					if !decode(w, r, &in) {
						return
					}
					if !backup.ID.MatchString(in.ID) {
						failure(w, 422, "INVALID_INPUT", "ID tidak valid")
						return
					}
					id = in.ID
				} else if !decode(w, r, &struct{}{}) {
					return
				}
				result, e := service.Repository(ctx, token, id, register, broker.Archive)
				if e != nil {
					accessError(w, e)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"data": result})
				return
			}
			if op, ok := databaseRoute(r); ok {
				serveDatabase(w, r, service, token, op)
				return
			}
			if route == "POST /lab/vaults/discover" || route == "POST /lab/vaults/connections" {
				var input struct{ ID string }
				if !decode(w, r, &input) {
					return
				}
				if input.ID == "" {
					failure(w, 422, "INVALID_INPUT", "ID koneksi diperlukan")
					return
				}
				list, e := service.Connections(ctx, token, input.ID, route == "POST /lab/vaults/connections", broker.Vaults)
				if e != nil {
					accessError(w, e)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"data": list[0]})
				return
			}
			if action := deployRoute(r); action != "" {
				serveDeploy(w, r, service, queue, token, action)
				return
			}
			if !strings.HasPrefix(route, "POST /lab/shield/totp/") && route != "POST /lab/access/reauth" && route != "POST /lab/shelves/volumes" && !strings.HasPrefix(route, "POST /lab/build/") && r.ContentLength != 0 && !decode(w, r, &struct{}{}) {
				return
			}
		}
		if op, ok := databaseRoute(r); ok {
			serveDatabase(w, r, service, token, op)
			return
		}
		if name := objectRoute(r); name != "" {
			target, e := service.DatabaseTarget(ctx, token, name)
			if e != nil {
				accessError(w, e)
				return
			}
			result, e := broker.Objects(ctx, name, target)
			if e != nil {
				accessError(w, e)
				return
			}
			if current, e := service.DatabaseTarget(ctx, token, name); e != nil || current != target {
				accessError(w, sessions.ErrForbidden)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"data": result})
			return
		}
		if action := deployRoute(r); action != "" {
			serveDeploy(w, r, service, queue, token, action)
			return
		}
		if r.URL.Path == "/lab/signals" || strings.HasPrefix(r.URL.Path, "/lab/vitals/") {
			servePulse(w, r, service, token, pulse, streams)
			return
		}
		if r.URL.Path == "/lab/runs" || strings.HasPrefix(r.URL.Path, "/lab/runs/") {
			serveJobs(w, r, service, queue, token)
			return
		}
		var err error
		var data any = struct{}{}
		switch route {
		case "GET /lab/console/targets":
			data, err = service.TerminalTargets(ctx, token, terminal.Inventory)
		case "GET /lab/vaults/connections":
			data, err = service.Connections(ctx, token, "", false, broker.Vaults)
		case "GET /lab/archive/repositories":
			var repo backup.Repository
			repo, err = service.Repository(ctx, token, "", false, broker.Archive)
			data = []backup.Repository{repo}
		case "POST /lab/build/validate", "POST /lab/build/port-suggestions":
			who, e := service.Current(ctx, token)
			if e != nil {
				accessError(w, e)
				return
			}
			if who.Role != "administrator" {
				accessError(w, sessions.ErrForbidden)
				return
			}
			var draft applications.Draft
			if !decode(w, r, &draft) {
				return
			}
			var inv storage.Inventory
			if len(draft.Mounts) > 0 {
				inv, err = storage.Read()
				if err != nil {
					break
				}
			}
			result := draft.Validate(func(id string) bool {
				a, e := service.ReadVolume(ctx, token, id)
				if e != nil {
					return false
				}
				d := inv.Reconcile(a)
				return d.Status == "mounted" || d.Status == "readonly"
			})
			result.CheckPorts(ctx, draft.Ports)
			data = result
		case "GET /lab/kits/catalog":
			if _, err = service.Current(ctx, token); err == nil {
				data = applications.Catalog()
			}
		case "GET /lab/bench/online-kits":
			data, err = service.Online(ctx, token)
		case "GET /lab/shelves/devices", "GET /lab/shelves/volumes":
			data, err = service.Volumes(ctx, token, route == "GET /lab/shelves/devices", storage.Read)
		case "POST /lab/shelves/volumes":
			var input struct {
				UUID string `json:"uuid"`
			}
			if !decode(w, r, &input) {
				return
			}
			err = service.Register(ctx, token, input.UUID, false, storage.Read)
		case "POST /lab/access/login":
			var input struct{ Username, Password string }
			if !decode(w, r, &input) {
				return
			}
			var issued string
			var required bool
			issued, required, err = service.Begin(ctx, input.Username, []byte(input.Password), ip, token)
			if err == nil {
				if required {
					writeCookie(w, challengeCookie, issued, sessions.ChallengeTTL)
				} else {
					writeCookie(w, challengeCookie, "", 0)
					writeCookie(w, sessionCookie, issued, sessions.AbsoluteTTL)
					w.Header().Set(middleware.CSRFHeader, guard.Token(issued))
				}
				data = map[string]bool{"mfaRequired": required}
			}
		case "POST /lab/shield/totp/enroll":
			var input struct{ Password string }
			if !decode(w, r, &input) {
				return
			}
			var seed string
			seed, err = service.StartTOTP(ctx, token, []byte(input.Password), ip)
			data = map[string]string{"seed": seed}
		case "POST /lab/shield/totp/confirm":
			var input struct{ Code string }
			if !decode(w, r, &input) {
				return
			}
			var codes []string
			token, codes, err = service.ConfirmTOTP(ctx, token, input.Code)
			if err == nil {
				writeCookie(w, sessionCookie, token, sessions.AbsoluteTTL)
				w.Header().Set(middleware.CSRFHeader, guard.Token(token))
				data = map[string][]string{"codes": codes}
			}
		case "POST /lab/access/mfa/verify":
			var input struct{ Code string }
			if !decode(w, r, &input) {
				return
			}
			token, err = service.Complete(ctx, readCookie(r, challengeCookie), input.Code, token, ip)
			if err == nil {
				writeCookie(w, challengeCookie, "", 0)
				writeCookie(w, sessionCookie, token, sessions.AbsoluteTTL)
			}
		case "GET /lab/access/me":
			data, err = service.Current(ctx, token)
		case "POST /lab/access/reauth":
			var input struct{ Password, Code string }
			if !decode(w, r, &input) {
				return
			}
			token, err = service.Reauth(ctx, token, []byte(input.Password), input.Code, ip)
			if err == nil {
				writeCookie(w, sessionCookie, token, 0)
			}
		case "POST /lab/access/logout":
			err = service.Revoke(ctx, token, "", false)
			writeCookie(w, sessionCookie, "", 0)
			writeCookie(w, challengeCookie, "", 0)
		case "GET /lab/passes":
			data, err = service.List(ctx, token)
		case "GET /lab/journal/events":
			data, err = service.Activity(ctx, token)
		case "POST /lab/passes/revoke-others":
			err = service.Revoke(ctx, token, "", true)
		default:
			if id, ok := listingID(r); ok {
				folder, e := url.PathUnescape(r.Header.Get("X-HL-Folder"))
				if e != nil || len(r.Header.Values("X-HL-Folder")) > 1 || !storage.ValidFolder(folder) {
					failure(w, 422, "INVALID_INPUT", "Folder tidak valid")
					return
				}
				var a storage.Approved
				a, err = service.ReadVolume(ctx, token, id)
				if err == nil {
					var inv storage.Inventory
					inv, err = storage.Read()
					d := inv.Reconcile(a)
					if err == nil && (d.Status == "mounted" || d.Status == "readonly") {
						data, err = broker.Entries(ctx, storage.Listing{Volume: a, Folder: folder})
					} else {
						err = storage.ErrUnavailable
					}
				}
				break
			}
			if uuid, ok := strings.CutPrefix(r.URL.Path, "/lab/shelves/volumes/"); ok {
				err = service.Register(ctx, token, uuid, true, storage.Read)
				break
			}
			id := strings.TrimPrefix(r.URL.Path, "/lab/passes/")
			err = service.Revoke(ctx, token, id, false)
		}
		if err != nil {
			accessError(w, err)
			return
		}
		switch route {
		case "GET /lab/access/me", "POST /lab/access/mfa/verify", "POST /lab/access/reauth":
			w.Header().Set(middleware.CSRFHeader, guard.Token(token))
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
}

func listingID(r *http.Request) (string, bool) {
	path, ok := strings.CutPrefix(r.URL.Path, "/lab/shelves/")
	id, end := strings.CutSuffix(path, "/entries")
	return id, ok && end && r.Method == "GET" && len(id) <= 64 && storage.UUID.MatchString(id)
}

func objectRoute(r *http.Request) string {
	path, ok := strings.CutPrefix(r.URL.Path, "/lab/vaults/")
	id, matched := strings.CutSuffix(path, "/objects")
	if r.Method == "GET" && ok && matched && database.ID.MatchString(id) {
		return id
	}
	return ""
}

func archiveVerify(r *http.Request) string {
	path, ok := strings.CutPrefix(r.URL.Path, "/lab/archive/repositories/")
	id, end := strings.CutSuffix(path, "/verify")
	if r.Method == "POST" && ok && end && backup.ID.MatchString(id) {
		return id
	}
	return ""
}

func knownRoute(r *http.Request, route string) bool {
	if profileRoute(route) {
		return true
	}
	if consoleRoute(r) {
		return true
	}
	if route == "GET /lab/console/targets" {
		return true
	}
	if kind, _ := archiveRoute(r); kind != "" {
		return true
	}
	if archiveVerify(r) != "" || route == "GET /lab/archive/repositories" || route == "POST /lab/archive/repositories" {
		return true
	}
	if _, ok := databaseRoute(r); ok {
		return true
	}
	if objectRoute(r) != "" {
		return true
	}
	if deployRoute(r) != "" {
		return true
	}
	if _, _, ok := fileRoute(r); ok {
		return true
	}
	if _, ok := listingID(r); ok {
		return true
	}
	switch route {
	case "GET /lab/vaults/connections", "POST /lab/vaults/connections", "POST /lab/vaults/discover":
		return true
	case "POST /lab/shield/totp/enroll", "POST /lab/shield/totp/confirm":
		return true
	case "GET /lab/access/setup", "POST /lab/access/setup/start", "POST /lab/access/setup/confirm", "POST /lab/build/validate", "POST /lab/build/port-suggestions":
		return true
	case "GET /lab/kits/catalog", "GET /lab/bench/online-kits", "GET /lab/shelves/devices", "GET /lab/shelves/volumes", "POST /lab/shelves/volumes":
		return true
	case "GET /lab/vitals/current", "GET /lab/vitals/history", "GET /lab/signals",
		"POST /lab/access/login", "POST /lab/access/mfa/verify", "GET /lab/access/me",
		"POST /lab/access/reauth", "POST /lab/access/logout", "GET /lab/passes",
		"POST /lab/passes/revoke-others", "GET /lab/runs", "GET /lab/journal/events":
		return true
	}
	if uuid, ok := strings.CutPrefix(r.URL.Path, "/lab/shelves/volumes/"); ok {
		return r.Method == "DELETE" && storage.UUID.MatchString(uuid) && len(uuid) <= 64
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/lab/passes/"); ok {
		return r.Method == "DELETE" && id != "" && !strings.Contains(id, "/")
	}
	if path, ok := strings.CutPrefix(r.URL.Path, "/lab/runs/"); ok {
		id, suffix, slash := strings.Cut(path, "/")
		return id != "" && (r.Method == "GET" && (!slash || suffix == "signals") ||
			r.Method == "POST" && suffix == "cancel")
	}
	return false
}
