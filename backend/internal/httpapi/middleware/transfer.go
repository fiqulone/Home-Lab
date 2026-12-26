package middleware

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"homelabs/internal/modules/sessions"
)

const MaxUpload = 1 << 20

var ErrTransfer = errors.New("invalid transfer request")

type Authorizer interface {
	Authorize(context.Context, string, sessions.Permission) (sessions.Identity, error)
}

func (g *Guard) Upload(w http.ResponseWriter, r *http.Request, service Authorizer, volume string) ([]byte, error) {
	token := sessionToken(r)
	if _, ok := g.Peer(r); !ok || r.Method != "POST" || r.URL.Path != "/lab/shelves/"+volume+"/upload" ||
		!g.ValidCSRF(r, token) || r.Header.Get("Content-Type") != "application/octet-stream" ||
		len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Upgrade") != "" ||
		r.Header.Get("Content-Encoding") != "" || r.ContentLength < 1 || r.ContentLength > MaxUpload {
		return nil, ErrTransfer
	}
	p := sessions.Permission{Kind: "volume", ID: volume, Action: "upload"}
	if _, err := service.Authorize(r.Context(), token, p); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxUpload))
	if err != nil || int64(len(data)) != r.ContentLength {
		return nil, ErrTransfer
	}
	return data, nil
}

func (g *Guard) Download(w http.ResponseWriter, r *http.Request, service Authorizer, volume string) error {
	token := sessionToken(r)
	if _, ok := g.Peer(r); !ok || r.Method != "GET" || r.ContentLength != 0 || (r.URL.Path != "/lab/shelves/"+volume+"/download" && r.URL.Path != "/lab/shelves/"+volume+"/preview") ||
		token == "" || r.Header.Get("Range") != "" || r.Header.Get("Upgrade") != "" {
		return ErrTransfer
	}
	p := sessions.Permission{Kind: "volume", ID: volume, Action: "download"}
	if _, err := service.Authorize(r.Context(), token, p); err != nil {
		return err
	}
	Headers(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="download.bin"`)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox; frame-ancestors 'none'")
	return nil
}

type TerminalBinding struct {
	ID        string
	SessionID string
	UserID    string
	TargetID  string
	ExpiresAt time.Time
}

func (g *Guard) WebSocket(r *http.Request, service Authorizer, binding TerminalBinding) error {
	token := sessionToken(r)
	if _, ok := g.Peer(r); !ok || r.Method != "GET" || r.ProtoMajor != 1 || r.ProtoMinor != 1 ||
		r.URL.Path != "/lab/console/sessions/"+binding.ID+"/ws" || binding.ID == "" ||
		token == "" || r.ContentLength != 0 || !time.Now().Before(binding.ExpiresAt) ||
		len(r.Header.Values("Upgrade")) != 1 || len(r.Header.Values("Connection")) != 1 ||
		len(r.Header.Values("Sec-WebSocket-Version")) != 1 ||
		!strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
		!strings.EqualFold(r.Header.Get("Connection"), "upgrade") ||
		r.Header.Get("Sec-WebSocket-Version") != "13" || len(r.Header.Values("Sec-WebSocket-Key")) != 1 {
		return ErrTransfer
	}
	key, err := base64.StdEncoding.Strict().DecodeString(r.Header.Get("Sec-WebSocket-Key"))
	if err != nil || len(key) != 16 {
		return ErrTransfer
	}
	p := sessions.Permission{Kind: "terminal", ID: binding.TargetID, Action: "connect"}
	who, err := service.Authorize(r.Context(), token, p)
	if err != nil {
		return err
	}
	if who.ID == "" || who.ID != binding.SessionID || who.UserID == "" || who.UserID != binding.UserID {
		return sessions.ErrForbidden
	}
	return nil
}

func sessionToken(r *http.Request) string {
	values := r.CookiesNamed("__Host-session")
	if len(values) != 1 {
		return ""
	}
	return values[0].Value
}

func (g *Guard) BindWebSocket(r *http.Request, service *sessions.Service, binding TerminalBinding, connection io.Closer) (context.CancelFunc, error) {
	if err := g.WebSocket(r, service, binding); err != nil {
		connection.Close()
		return nil, err
	}
	ctx, stop := context.WithDeadline(r.Context(), binding.ExpiresAt)
	stream, cancel := service.Watch(ctx, sessionToken(r), sessions.Permission{Kind: "terminal", ID: binding.TargetID, Action: "connect"})
	context.AfterFunc(stream, func() {
		stop()
		connection.Close()
	})
	return cancel, nil
}
