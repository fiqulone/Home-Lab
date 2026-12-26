package httpapi

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"

	"homelabs/internal/modules/monitor"
	"homelabs/internal/modules/sessions"
)

func servePulse(w http.ResponseWriter, r *http.Request, service *sessions.Service, token string, pulse *monitor.Pulse, streams chan struct{}) {
	permission := sessions.Permission{Kind: "metrics", Action: "read"}
	if _, err := service.Authorize(r.Context(), token, permission); err != nil {
		accessError(w, err)
		return
	}
	if r.URL.Path != "/lab/signals" {
		history := pulse.Sample()
		var data any = history
		if r.URL.Path == "/lab/vitals/current" {
			data = history[len(history)-1]
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
		return
	}
	select {
	case streams <- struct{}{}:
		defer func() { <-streams }()
	default:
		failure(w, 503, "UNAVAILABLE", "Stream penuh")
		return
	}
	ctx, cancel := service.Watch(r.Context(), token, permission)
	defer cancel()
	controller := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	var previous *float64
	for ctx.Err() == nil {
		history := pulse.Sample()
		s := history[len(history)-1]
		if _, err := service.Authorize(ctx, token, permission); err != nil {
			return
		}
		id := s.At.UnixMilli()
		body, err := json.Marshal(map[string]any{"id": id, "timestamp": s.At, "type": "metrics", "payload": s})
		if err != nil || controller.SetWriteDeadline(time.Now().Add(10*time.Second)) != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: metrics\ndata: %s\n\n", id, body); err != nil || controller.Flush() != nil {
			return
		}
		delay := time.Second
		if previous != nil && s.CPU != nil && math.Abs(*previous-*s.CPU) < 3 {
			delay = 3 * time.Second
		}
		previous = s.CPU
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
