package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouter(t *testing.T) {
	router := Router()
	for _, test := range []struct {
		method, path string
		status       int
		content      string
	}{
		{"GET", "/", 200, "text/html"},
		{"GET", "/kits", 200, "text/html"},
		{"GET", "/lab", 404, "application/json"},
		{"GET", "/lab/bench/health", 404, "application/json"},
		{"POST", "/lab/access/login", 404, "application/json"},
		{"GET", "/lab/passes", 404, "application/json"},
		{"POST", "/lab/unknown", 404, "application/json"},
		{"GET", "/assets/missing.js", 404, "text/plain"},
		{"POST", "/", 405, ""},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(test.method, test.path, nil))
		if w.Code != test.status || !strings.HasPrefix(w.Header().Get("Content-Type"), test.content) {
			t.Errorf("%s %s: %d %v", test.method, test.path, w.Code, w.Header())
		}
	}
}

func TestPrivateHealth(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	var previous string
	for _, status := range []int{200, 503} {
		handler := Logged(logger, Health(func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("missing health timeout")
			}
			if status == 503 {
				return errors.New("private-value")
			}
			return nil
		}))
		r := httptest.NewRequest("GET", "/lab/bench/health?q=private-value", nil)
		r.Header.Set("Authorization", "private-value")
		r.Header.Set("X-Request-ID", "private-value")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		id := w.Header().Get("X-Request-ID")
		if w.Code != status || id == "" || id == previous || !json.Valid(w.Body.Bytes()) {
			t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
		}
		if status == 503 && !strings.Contains(w.Body.String(), id) {
			t.Fatal("missing request ID")
		}
		if !strings.Contains(logs.String(), id) || strings.Contains(logs.String()+w.Body.String(), "private-value") {
			t.Fatal("unsafe request logging")
		}
		previous = id
	}
}
