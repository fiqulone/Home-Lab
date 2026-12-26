package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/modules/terminal"
)

const consolePath = "/lab/console/sessions"

var consoleID = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func consoleRoute(r *http.Request) bool {
	if r.Method == "POST" {
		return r.URL.Path == consolePath
	}
	path, ok := strings.CutPrefix(r.URL.Path, consolePath+"/")
	if !ok {
		return false
	}
	id, ws := strings.CutSuffix(path, "/ws")
	return consoleID.MatchString(id) && (ws && r.Method == "GET" || !ws && r.Method == "DELETE")
}

type consoleSession struct {
	middleware.TerminalBinding
	target terminal.Target
	used   bool
	ctx    context.Context
	cancel context.CancelFunc
}
type consolePool struct {
	sync.Mutex
	entries   map[string]*consoleSession
	inventory func(context.Context) ([]terminal.Target, error)
	connect   func(context.Context, terminal.Target) (terminal.Channel, error)
}

func (p *consolePool) reserve(who sessions.Identity, t terminal.Target) *consoleSession {
	p.Lock()
	defer p.Unlock()
	for id, s := range p.entries {
		if s.ctx.Err() != nil {
			delete(p.entries, id)
			continue
		}
		if s.SessionID == who.ID {
			return nil
		}
	}
	if len(p.entries) >= 4 {
		return nil
	}
	end := time.Now().Add(2 * time.Minute)
	ctx, cancel := context.WithDeadline(context.Background(), end)
	s := &consoleSession{TerminalBinding: middleware.TerminalBinding{ID: rand.Text(), SessionID: who.ID, UserID: who.UserID, TargetID: t.Name, ExpiresAt: end}, target: t, ctx: ctx, cancel: cancel}
	p.entries[s.ID] = s
	context.AfterFunc(ctx, func() { p.Lock(); delete(p.entries, s.ID); p.Unlock() })
	return s
}

func (p *consolePool) serve(w http.ResponseWriter, r *http.Request, g *middleware.Guard, svc *sessions.Service, token string) {
	deny := func() { accessError(w, sessions.ErrForbidden) }
	if r.Header.Get("Content-Encoding") != "" || r.Method != "GET" && (!g.ValidCSRF(r, token) || r.Header.Get("Upgrade") != "") {
		deny()
		return
	}
	ctx := r.Context()
	if r.Method == "POST" {
		var input struct{ Name, Revision string }
		if !decode(w, r, &input) {
			return
		}
		who, err := svc.ConsoleAccess(ctx, token, input.Name, false)
		if err != nil {
			deny()
			return
		}
		items, err := svc.TerminalTargets(ctx, token, p.inventory)
		if err != nil {
			deny()
			return
		}
		for _, t := range items {
			if t.Name != input.Name || t.Revision != input.Revision || !t.Running {
				continue
			}
			s := p.reserve(who, t)
			if s == nil {
				failure(w, 429, "BUSY", "Batas sesi terminal tercapai")
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"id": s.ID}})
			return
		}
		deny()
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, consolePath+"/"), "/ws")
	p.Lock()
	s := p.entries[id]
	p.Unlock()
	if s == nil || r.ContentLength != 0 {
		deny()
		return
	}
	who, err := svc.Current(ctx, token)
	if err != nil || who.ID != s.SessionID || who.UserID != s.UserID {
		deny()
		return
	}
	if r.Method == "DELETE" {
		s.cancel()
		json.NewEncoder(w).Encode(map[string]any{"data": struct{}{}})
		return
	}
	if g.WebSocket(r, svc, s.TerminalBinding) != nil {
		deny()
		return
	}
	p.Lock()
	if s.used || s.ctx.Err() != nil {
		p.Unlock()
		deny()
		return
	}
	s.used = true
	p.Unlock()
	if _, err = svc.ConsoleAccess(ctx, token, s.TargetID, true); err != nil {
		s.cancel()
		deny()
		return
	}
	stream, stop := svc.Watch(s.ctx, token, sessions.Permission{Kind: "terminal", ID: s.TargetID, Action: "connect"})
	defer stop()
	stream, stopRead := svc.Watch(stream, token, sessions.Permission{Kind: "container", ID: s.TargetID, Action: "read"})
	defer stopRead()
	channel, err := p.connect(stream, s.target)
	if err != nil {
		s.cancel()
		failure(w, 503, "UNAVAILABLE", "Terminal tidak tersedia")
		return
	}
	if _, err = svc.ConsoleAccess(stream, token, s.TargetID, false); err != nil {
		s.cancel()
		channel.Close()
		deny()
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.cancel()
		channel.Close()
		return
	}
	defer conn.CloseNow()
	defer channel.Close()
	defer s.cancel()
	conn.SetReadLimit(16)
	var next, window time.Time
	var line string
	frames := 0
	for {
		idle, cancel := context.WithTimeout(stream, time.Minute)
		kind, data, e := conn.Read(idle)
		cancel()
		if e != nil || kind != websocket.MessageText {
			return
		}
		now := time.Now()
		if !now.Before(window) {
			window = now.Add(time.Second)
			frames = 0
		}
		frames++
		if frames > 24 {
			return
		}
		op := string(data)
		if len(op) == 1 {
			switch {
			case op == "\r":
				op, line = line, ""
			case op == "\b":
				if len(line) > 0 {
					line = line[:len(line)-1]
				}
				continue
			case strings.Contains("uidpwty", op) && len(line) < 3:
				line += op
				continue
			default:
				return
			}
		}
		result := terminal.Result(op)
		if result == "" {
			return
		}
		resize := strings.HasPrefix(op, "size ")
		if !resize {
			if now.Before(next) {
				return
			}
			next = now.Add(time.Second)
			line = ""
		}
		if _, e = svc.ConsoleAccess(stream, token, s.TargetID, false); e != nil || !channel.Run(op) {
			return
		}
		if resize {
			continue
		}
		if _, e = svc.ConsoleAccess(stream, token, s.TargetID, false); e != nil || conn.Write(stream, websocket.MessageText, []byte(result)) != nil {
			return
		}
	}
}
