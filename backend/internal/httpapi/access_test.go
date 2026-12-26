package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pquerna/otp/totp"
	"homelabs/internal/modules/terminal"

	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/applications"
	"homelabs/internal/modules/auth"
	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/platform/secrets"
	"homelabs/internal/platform/sqlite"
)

func TestAccess(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	key := make([]byte, 32)
	rand.Read(key)
	t.Setenv("CREDENTIALS_DIRECTORY", root)
	if err := os.WriteFile(filepath.Join(root, "homelabs-totp"), key, 0400); err != nil {
		t.Fatal(err)
	}
	aead, err := secrets.LoadTOTP()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(ctx, filepath.Join(root, "panel"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	password := rand.Text()
	account := auth.New(store)
	if err := account.Setup(ctx, "owner", []byte(password)); err != nil {
		t.Fatal(err)
	}
	id, err := account.VerifyPassword(ctx, "owner", []byte(password), netip.IPv6Loopback())
	if err != nil {
		t.Fatal(err)
	}
	seed, err := auth.NewSeed("owner")
	if err != nil {
		t.Fatal(err)
	}
	factors := auth.NewFactors(aead)
	confirmation, err := totp.GenerateCode(seed, time.Now().Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := account.Enroll(ctx, factors, id, seed, confirmation, ""); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	queue := jobs.New(store)
	service := sessions.New(store, factors)
	target := terminal.Target{Name: "test", Running: true, Revision: rand.Text(), Path: "/data"}
	closed := make(chan bool, 4)
	pool := &consolePool{entries: map[string]*consoleSession{}, inventory: func(context.Context) ([]terminal.Target, error) { return []terminal.Target{target}, nil }, connect: func(_ context.Context, item terminal.Target) (terminal.Channel, error) {
		if item != target {
			return nil, sessions.ErrForbidden
		}
		return testPTY(closed), nil
	}}
	access := accessWithConsole(service, queue, root, pool)
	handler := Logged(slog.New(slog.NewJSONHandler(&logs, nil)), access)
	var csrf string
	call := func(method, path string, input any, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if input == nil {
			body = nil
		}
		r := httptest.NewRequest(method, "https://"+panelHost+path, bytes.NewReader(body))
		r.Header.Set("Origin", "https://"+panelHost)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Real-IP", "127.0.0.1")
		r.Header.Set("Content-Type", "application/json")
		if path == "/lab/build/runs" {
			r.Header.Set("Idempotency-Key", "fc298882-6fa9-4a66-b029-b6441c33a319")
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response for %s: %d", path, w.Code)
		}
		return w
	}
	login := call("POST", "/lab/access/login", map[string]string{"username": "owner", "password": password}, nil, 200)
	challenge := checkedCookie(t, login, challengeCookie)
	call("GET", "/lab/access/me", nil, challenge, 401)
	code, err := totp.GenerateCode(seed, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	login = call("POST", "/lab/access/mfa/verify", map[string]string{"code": code}, challenge, 200)
	session := checkedCookie(t, login, sessionCookie)
	call("GET", "/lab/kits/catalog", nil, nil, 401)
	call("GET", "/lab/kits/catalog", nil, session, 200)
	call("GET", "/lab/kits/installed", nil, nil, 401)
	call("GET", "/lab/kits/installed", nil, session, 200)
	call("GET", "/lab/capsules", nil, nil, 401)
	call("GET", "/lab/vaults/connections", nil, nil, 401)
	call("GET", "/lab/archive/repositories", nil, nil, 401)
	call("GET", "/lab/console/targets", nil, nil, 401)
	call("GET", "/lab/console/targets", nil, session, 403)
	call("GET", "/lab/console/targets/host", nil, session, 404)
	call("GET", "/lab/archive/snapshots", nil, nil, 401)
	call("GET", "/lab/archive/guard", nil, nil, 401)
	call("GET", "/lab/archive/schedules", nil, nil, 401)
	call("POST", "/lab/archive/restore-runs", map[string]string{}, session, 403)
	call("POST", "/lab/archive/runs", map[string]string{}, session, 403)
	call("POST", "/lab/archive/guard", map[string]string{}, session, 403)
	call("PATCH", "/lab/archive/schedules/safe", map[string]string{}, session, 403)
	call("POST", "/lab/archive/repositories/safe/verify", map[string]string{}, session, 403)
	call("GET", "/lab/archive/repositories/safe/verify", nil, session, 404)
	call("GET", "/lab/vaults/demo/objects", nil, session, 403)
	call("GET", "/lab/vaults/demo/catalog", nil, session, 403)
	call("POST", "/lab/vaults/demo/credentials/reveal", map[string]string{"name": "demo"}, session, 403)
	call("GET", "/lab/vaults/demo/credentials/reveal", nil, session, 404)
	call("GET", "/lab/vaults/demo/objects/extra", nil, session, 404)
	call("POST", "/lab/vaults/discover", map[string]string{"id": "demo"}, session, 403)
	call("GET", "/lab/capsules/demo", nil, session, 403)
	call("GET", "/lab/capsules/demo/logs", nil, session, 403)
	call("GET", "/lab/capsules/demo/env", nil, session, 404)
	call("POST", "/lab/capsules/demo/actions", map[string]any{}, session, 403)
	call("POST", "/lab/build/runs", map[string]any{}, session, 403)
	for _, path := range []string{"/lab/shelves/devices", "/lab/shelves/volumes", "/lab/bench/online-kits"} {
		call("GET", path, nil, nil, 401)
	}
	call("POST", "/lab/shelves/volumes", map[string]string{"uuid": "abcd"}, session, 403)
	call("POST", "/lab/shelves/abcd/operations", map[string]string{"action": "trash", "path": "x"}, session, 403)
	call("POST", "/lab/shelves/abcd/upload", nil, session, 403)
	call("GET", "/lab/shelves/abcd/entries", nil, session, 403)
	call("GET", "/lab/shelves/abcd/preview", nil, session, 422)
	call("GET", "/lab/shelves/abcd/download", nil, session, 422)
	call("POST", "/lab/access/login", map[string]string{"password": strings.Repeat("x", 4096)}, nil, 413)
	call("POST", "/lab/access/login", map[string]string{"extra": "field"}, nil, 422)
	call("POST", "/lab/access/logout", nil, session, 403)
	csrf = rand.Text()
	call("POST", "/lab/build/validate", map[string]any{}, session, 403)
	call("POST", "/lab/build/port-suggestions", map[string]any{}, session, 403)
	call("POST", "/lab/access/logout", nil, session, 403)
	me := call("GET", "/lab/access/me", nil, session, 200)
	csrf = me.Header().Get("X-CSRF-Token")
	call("POST", "/lab/archive/repositories", map[string]string{"id": "safe", "bucket": "other"}, session, 422)
	call("POST", "/lab/vaults/demo/query", map[string]string{"sql": "SELECT 1"}, session, 422)
	call("POST", "/lab/vaults/demo/restore", map[string]string{"name": "demo", "confirm": "demo", "destination": "copy"}, session, 403)
	call("POST", "/lab/vaults/discover", map[string]string{"id": "demo"}, session, 403)
	call("POST", "/lab/vaults/connections", map[string]string{"id": "demo", "password": "forbidden"}, session, 422)
	call("POST", "/lab/vaults/connections", map[string]string{"id": "demo"}, session, 403)
	call("POST", "/lab/build/runs", map[string]any{"privileged": true}, session, 422)
	var catalog []struct{ ID, Image, Digest string }
	if err := json.Unmarshal(applications.Catalog(), &catalog); err != nil {
		t.Fatal(err)
	}
	op := applications.Operation{Action: "install"}
	for _, item := range catalog {
		if item.ID == "adminer" {
			op.Draft = applications.Draft{Name: "demo", Image: item.Image, Digest: item.Digest, CPU: 500, Memory: 512, Ports: []applications.Port{{Host: 18080, Container: 8080}}}
		}
	}
	call("POST", "/lab/build/runs", op, session, 403)
	if err := store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO resource_grants VALUES(?,'application','demo','','manage',?)", id, time.Now().Add(time.Hour).Unix())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	call("POST", "/lab/build/runs", op, session, 403)
	if err := store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sessions SET reauthenticated_at=? WHERE user_id=?", time.Now().Unix(), id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/lab/links/status", "/lab/links/interfaces", "/lab/controls", "/lab/controls/updates"} {
		call("GET", path, nil, nil, 401)
		call("GET", path, nil, session, 200)
	}
	prefs := map[string]any{"alias": "lab-a", "locale": "id-ID", "timezone": "UTC", "revision": 1}
	saved := csrf
	csrf = ""
	call("PATCH", "/lab/controls", prefs, session, 403)
	csrf = saved
	call("PATCH", "/lab/controls", map[string]any{"debug": true}, session, 422)
	call("PATCH", "/lab/controls", prefs, session, 200)
	call("PATCH", "/lab/controls", prefs, session, 409)
	call("PATCH", "/lab/links/interfaces", map[string]any{"name": "auto", "revision": 2}, session, 200)
	call("PATCH", "/lab/links/interfaces", map[string]any{"name": "0.0.0.0", "revision": 3}, session, 422)
	created := call("POST", "/lab/build/runs", op, session, 202)
	if created.Body.String() != call("POST", "/lab/build/runs", op, session, 202).Body.String() {
		t.Fatal("duplicate deployment")
	}
	op.Draft.CPU++
	call("POST", "/lab/build/runs", op, session, 409)
	op.Draft.Image = "other.invalid/demo"
	call("POST", "/lab/build/runs", op, session, 422)
	call("POST", "/lab/build/validate", map[string]any{"privileged": true}, session, 422)
	call("POST", "/lab/build/validate", map[string]any{"name": "demo"}, session, 200)
	call("POST", "/lab/build/port-suggestions", map[string]any{"name": "demo"}, session, 200)
	call("POST", "/lab/shelves/volumes", map[string]string{"uuid": "abcd", "path": "/"}, session, 422)
	call("POST", "/lab/shelves/volumes", map[string]string{"uuid": "abcd"}, session, 403)
	call("DELETE", "/lab/shelves/volumes/abcd", nil, session, 403)
	if csrf == "" || csrf != login.Header().Get("X-CSRF-Token") {
		t.Fatal("missing or inconsistent CSRF header")
	}
	if !strings.Contains(me.Body.String(), `"username":"owner"`) {
		t.Fatal("missing identity")
	}
	list := call("GET", "/lab/passes", nil, session, 200)
	job, err := queue.Enqueue(ctx, id, "my-job", "system")
	if err != nil {
		t.Fatal(err)
	}
	other, err := queue.Enqueue(ctx, "other", "their-job", "files")
	if err != nil {
		t.Fatal(err)
	}
	items := call("GET", "/lab/runs", nil, session, 200)
	if strings.Contains(items.Body.String(), other.ID) || !strings.Contains(items.Body.String(), job.ID) {
		t.Fatal("incorrect job scope")
	}
	call("GET", "/lab/runs/"+other.ID, nil, session, 404)
	call("GET", "/lab/runs/"+other.ID+"/signals", nil, session, 404)
	call("POST", "/lab/runs/"+other.ID+"/cancel", nil, session, 404)
	call("POST", "/lab/runs/"+job.ID+"/cancel", map[string]string{"actor": "other"}, session, 422)
	call("POST", "/lab/runs/"+job.ID+"/cancel", nil, session, 200)
	call("GET", "/lab/runs/"+job.ID, nil, session, 200)
	call("GET", "/lab/runs/unknown/extra", nil, session, 404)
	streamServer := httptest.NewServer(access)
	defer streamServer.Close()
	client := streamServer.Client()
	client.Timeout = 4 * time.Second
	for _, path := range []string{"/lab/vitals/current", "/lab/vitals/history", "/lab/signals"} {
		call("GET", path, nil, nil, 401)
	}
	call("GET", "/lab/vitals/current", nil, session, 200)
	call("GET", "/lab/vitals/history", nil, session, 200)
	req, err := http.NewRequestWithContext(ctx, "GET", streamServer.URL+"/lab/runs/"+job.ID+"/signals", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = panelHost
	req.AddCookie(session)
	req.Header.Set("Origin", "https://"+panelHost)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Real-IP", "127.0.0.1")
	req.Header.Set("Last-Event-ID", "1")
	metrics := req.Clone(ctx)
	metrics.URL.Path = "/lab/signals"
	started := time.Now()
	pulse, err := client.Do(metrics)
	if err != nil {
		t.Fatal(err)
	}
	defer pulse.Body.Close()
	frames := bufio.NewReader(pulse.Body)
	if line, err := frames.ReadString('\n'); err != nil || !strings.HasPrefix(line, "id: ") {
		t.Fatal("missing metrics", err)
	}
	if line, err := frames.ReadString('\n'); err != nil || line != "event: metrics\n" {
		t.Fatal("invalid metrics", err)
	}
	metricsLatency := time.Since(started)
	stream, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	reader := bufio.NewReader(stream.Body)
	if line, err := reader.ReadString('\n'); err != nil || line != "id: 2\n" {
		t.Fatal("SSE replay failed", err)
	}
	ws := httptest.NewRequest("GET", middleware.Origin+"/lab/console/sessions/term/ws", nil)
	ws.Header = req.Header.Clone()
	ws.Header.Set("Upgrade", "websocket")
	ws.Header.Set("Connection", "upgrade")
	ws.Header.Set("Sec-WebSocket-Version", "13")
	ws.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(key[:16]))
	who, err := service.Current(ctx, session.Value)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Minute)
	err = store.Transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET reauthenticated_at=? WHERE id=?", time.Now().Unix(), who.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO resource_grants VALUES (?,'terminal','test','','connect',?),(?,'container','test','','read',?)`, id, until.Unix(), id, until.Unix())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	binding := middleware.TerminalBinding{ID: "term", UserID: id, SessionID: who.ID, TargetID: "test", ExpiresAt: until}
	server, peer := net.Pipe()
	defer peer.Close()
	stop, err := middleware.NewGuard().BindWebSocket(ws, service, binding, server)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	input := map[string]string{"name": "test", "revision": target.Revision}
	call("POST", consolePath, map[string]string{"name": "test", "revision": rand.Text()}, session, 403)
	call("POST", consolePath, map[string]string{"name": "host", "revision": target.Revision}, session, 403)
	res := call("POST", consolePath, input, session, 200)
	var ticket struct{ Data struct{ ID string } }
	if json.Unmarshal(res.Body.Bytes(), &ticket) != nil || !consoleID.MatchString(ticket.Data.ID) {
		t.Fatal(res.Body)
	}
	call("POST", consolePath, input, session, 429)
	url := "ws" + strings.TrimPrefix(streamServer.URL, "http") + consolePath + "/" + ticket.Data.ID + "/ws"
	opts := &websocket.DialOptions{Host: panelHost, HTTPHeader: req.Header.Clone()}
	opts.HTTPHeader.Set("Origin", "https://example.org")
	if _, _, e := websocket.Dial(ctx, url, opts); e == nil {
		t.Fatal("foreign origin")
	}
	opts.HTTPHeader.Set("Origin", middleware.Origin)
	started = time.Now()
	socket, _, e := websocket.Dial(ctx, url, opts)
	if e != nil {
		t.Fatal(e)
	}
	wsLatency := time.Since(started)
	defer socket.CloseNow()
	if _, _, e = websocket.Dial(ctx, url, opts); e == nil {
		t.Fatal("reused ticket")
	}
	check, finish := context.WithTimeout(ctx, 6*time.Second)
	defer finish()
	awaitClose := func() {
		t.Helper()
		select {
		case <-closed:
		case <-check.Done():
			t.Fatal("PTY not closed")
		}
	}
	started = time.Now()
	for _, key := range []string{"size 24 80", "u", "p", "\b", "i", "d", "\r"} {
		if e = socket.Write(check, websocket.MessageText, []byte(key)); e != nil {
			t.Fatal(e)
		}
	}
	if _, reply, e := socket.Read(check); e != nil || string(reply) != "33" {
		t.Fatal("diagnostic", e)
	}
	t.Logf("2 SSE + 1 WS: metrics headers and event type %s, WS handshake %s, diagnostic round trip %s", metricsLatency, wsLatency, time.Since(started))
	if err = store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM resource_grants WHERE kind='container' AND resource_id='test'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, e = socket.Read(check); e == nil || check.Err() != nil {
		t.Fatal("read permission revoked", e)
	}
	awaitClose()
	if err = store.Transaction(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO resource_grants VALUES (?,'container','test','','read',?)", id, until.Unix())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"sh", strings.Repeat("u", 17)} {
		res = call("POST", consolePath, input, session, 200)
		if json.Unmarshal(res.Body.Bytes(), &ticket) != nil {
			t.Fatal(res.Body)
		}
		path := "ws" + strings.TrimPrefix(streamServer.URL, "http") + consolePath + "/" + ticket.Data.ID + "/ws"
		rejected, _, err := websocket.Dial(check, path, opts)
		if err != nil {
			t.Fatal(err)
		}
		if err = rejected.Write(check, websocket.MessageText, []byte(op)); err != nil {
			t.Fatal(err)
		}
		if _, _, err = rejected.Read(check); err == nil || check.Err() != nil {
			t.Fatal("unexpected input accepted", err)
		}
		rejected.CloseNow()
		awaitClose()
	}
	res = call("POST", consolePath, input, session, 200)
	if json.Unmarshal(res.Body.Bytes(), &ticket) != nil {
		t.Fatal(res.Body)
	}
	url = "ws" + strings.TrimPrefix(streamServer.URL, "http") + consolePath + "/" + ticket.Data.ID + "/ws"
	socket, _, e = websocket.Dial(ctx, url, opts)
	if e != nil {
		t.Fatal(e)
	}
	defer socket.CloseNow()
	call("POST", "/lab/access/logout", nil, session, 200)
	if _, _, e := socket.Read(check); e == nil || check.Err() != nil {
		t.Fatal("socket remained open", e)
	}
	awaitClose()
	if _, err := io.Copy(io.Discard, frames); err != nil {
		t.Fatal("metrics still open", err)
	}
	peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatal("WebSocket transport still open", err)
	}
	call("GET", "/lab/journal/events", nil, session, 401)
	if _, err := io.Copy(io.Discard, reader); err != nil {
		t.Fatal("SSE did not close after logout", err)
	}
	call("GET", "/lab/access/me", nil, session, 401)
	for _, value := range []string{password, seed, challenge.Value, session.Value, csrf} {
		if strings.Contains(logs.String()+list.Body.String()+me.Body.String()+login.Body.String(), value) {
			t.Fatal("sensitive value exposed")
		}
	}
}

func checkedCookie(t *testing.T, w *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == name && c.Path == "/" && c.Domain == "" && c.HttpOnly && c.Secure &&
			c.SameSite == http.SameSiteStrictMode && len(c.Value) == 43 {
			return c
		}
	}
	t.Fatal("missing protected cookie")
	return nil
}

func TestAccessOrigin(t *testing.T) {
	for _, origin := range []string{"", "https://other.home.arpa", "http://" + panelHost} {
		r := httptest.NewRequest("POST", "https://"+panelHost+"/lab/access/login", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Real-IP", "127.0.0.1")
		w := httptest.NewRecorder()
		Access(nil, nil, "").ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("unexpected origin accepted")
		}
	}
}

func TestAccessLimits(t *testing.T) {
	handler := Access(nil, nil, "")
	for _, tc := range []struct {
		body   string
		status int
	}{
		{"null", 422},
		{"{}{}", 422},
		{strings.Repeat(" ", 4096) + "{}", 413},
	} {
		req := httptest.NewRequest("POST", "https://"+panelHost+"/lab/access/login", strings.NewReader(tc.body))
		req.ContentLength = -1
		req.Header.Set("Origin", "https://"+panelHost)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Real-IP", "127.0.0.1")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.status || w.Header().Get("Content-Security-Policy") == "" ||
			w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("invalid response: %d", w.Code)
		}
	}
}
