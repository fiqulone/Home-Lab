package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/sessions"
)

const setupCookie = "__Host-setup"

func serveSetup(w http.ResponseWriter, r *http.Request, g *middleware.Guard, setup *sessions.Setup) {
	ctx := r.Context()
	required, open, err := setup.Status(ctx)
	if err != nil {
		accessError(w, err)
		return
	}
	send := func(data any) { json.NewEncoder(w).Encode(map[string]any{"data": data}) }
	if r.Method == "GET" {
		send(map[string]bool{"required": required, "open": open, "direct": open && setup.Direct()})
		return
	}
	if !required {
		failure(w, 409, "INITIALIZED", "Setup sudah selesai")
		return
	}
	if !open {
		accessError(w, auth.ErrLimited)
		return
	}
	if r.URL.Path == "/lab/access/setup/start" {
		var input struct{ Username, LocalCode string }
		if !decode(w, r, &input) {
			return
		}
		token, seed, e := setup.Start(ctx, input.Username, input.LocalCode)
		err = e
		if err == nil {
			writeCookie(w, setupCookie, token, 15*time.Minute)
			w.Header().Set(middleware.CSRFHeader, g.Token(token))
			send(map[string]string{"seed": seed})
			return
		}
	} else {
		token := readCookie(r, setupCookie)
		if !g.ValidCSRF(r, token) {
			failure(w, 403, "FORBIDDEN", "Akses ditolak")
			return
		}
		var input struct {
			Password, Code string
			SkipTOTP       bool
		}
		if !decode(w, r, &input) {
			return
		}
		password := []byte(input.Password)
		defer clear(password)
		codes, e := setup.Confirm(ctx, token, password, input.Code, input.SkipTOTP)
		err = e
		if err == nil {
			writeCookie(w, setupCookie, "", 0)
			send(map[string]any{"codes": codes})
			return
		}
	}
	switch err {
	case auth.ErrInitialized:
		failure(w, 409, "INITIALIZED", "Setup sudah selesai")
	case auth.ErrInvalid:
		failure(w, 422, "INVALID_INPUT", "Periksa nama dan password")
	case auth.ErrDenied:
		failure(w, 403, "DENIED", "Verifikasi setup gagal")
	default:
		accessError(w, err)
	}
}
