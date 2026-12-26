package middleware

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"homelabs/internal/modules/sessions"
)

type permit struct {
	token string
	want  sessions.Permission
}

func (p permit) Authorize(_ context.Context, token string, got sessions.Permission) (sessions.Identity, error) {
	if p.want != got || p.token != token {
		return sessions.Identity{}, sessions.ErrForbidden
	}
	return sessions.Identity{ID: "session", UserID: "user"}, nil
}

func request(method, path, token string) *http.Request {
	r := httptest.NewRequest(method, Origin+path, nil)
	r.Header.Set("Origin", Origin)
	r.Header.Set("X-Real-IP", "127.0.0.1")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	return r
}

func TestCSRF(t *testing.T) {
	g := NewGuard()
	token := rand.Text()
	r := request("POST", "/lab/access/logout", token)
	r.Header.Set(CSRFHeader, g.Token(token))
	if !g.ValidCSRF(r, token) || g.ValidCSRF(r, rand.Text()) || NewGuard().ValidCSRF(r, token) {
		t.Fatal("invalid CSRF binding")
	}
	r.Header.Add(CSRFHeader, g.Token(token))
	if g.ValidCSRF(r, token) {
		t.Fatal("ambiguous CSRF header")
	}
}

func TestOrigin(t *testing.T) {
	g := NewGuard()
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.Header.Del("Origin") },
		func(r *http.Request) { r.Header.Add("Origin", Origin) },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		func(r *http.Request) { r.Header.Set("X-Real-IP", "192.0.2.1") },
		func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "http") },
		func(r *http.Request) { r.Host = "other.home.arpa" },
	} {
		r := request("POST", "/lab/access/login", rand.Text())
		change(r)
		if _, ok := g.Peer(r); ok {
			t.Fatal("invalid origin accepted")
		}
	}
}

func TestTransfers(t *testing.T) {
	g := NewGuard()
	token := rand.Text()
	service := permit{token, sessions.Permission{Kind: "volume", ID: "disk", Action: "upload"}}
	r := request("POST", "/lab/shelves/disk/upload", token)
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set(CSRFHeader, g.Token(token))
	w := httptest.NewRecorder()
	r.ContentLength = MaxUpload + 1
	if _, err := g.Upload(w, r, service, "disk"); !errors.Is(err, ErrTransfer) {
		t.Fatal("oversized upload accepted")
	}
	r.ContentLength = 3
	r.Body = httptest.NewRequest("POST", "/", strings.NewReader("abc")).Body
	if data, err := g.Upload(w, r, service, "disk"); err != nil || string(data) != "abc" {
		t.Fatal("authorized upload failed", err)
	}
	r = request("GET", "/lab/shelves/disk/download", token)
	if err := g.Download(w, r, service, "disk"); !errors.Is(err, sessions.ErrForbidden) {
		t.Fatal("upload permission allowed download")
	}
	service.want.Action = "download"
	if err := g.Download(w, r, service, "disk"); err != nil || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("download policy failed", err)
	}
}

func TestWebSocket(t *testing.T) {
	g := NewGuard()
	token := rand.Text()
	service := permit{token, sessions.Permission{Kind: "terminal", ID: "target", Action: "connect"}}
	binding := TerminalBinding{ID: "term", UserID: "user", SessionID: "session", TargetID: "target", ExpiresAt: time.Now().Add(time.Minute)}
	r := request("GET", "/lab/console/sessions/term/ws", token)
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Connection", "upgrade")
	r.Header.Set("Sec-WebSocket-Version", "13")
	key := make([]byte, 16)
	rand.Read(key)
	r.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(key))
	if err := g.WebSocket(r, service, binding); err != nil {
		t.Fatal(err)
	}
	binding.SessionID = "other"
	if err := g.WebSocket(r, service, binding); err == nil {
		t.Fatal("wrong session")
	}
	binding.SessionID = "session"
	r.Header.Del("Origin")
	if err := g.WebSocket(r, service, binding); err == nil {
		t.Fatal("missing websocket origin")
	}
}
