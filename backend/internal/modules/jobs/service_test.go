package jobs

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"homelabs/internal/modules/applications"
	"homelabs/internal/platform/sqlite"
	"homelabs/internal/worker/protocol"
)

func TestDeploymentRecovery(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "state")
	s := open(t, dir)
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
	auth := func(*sql.Tx) (string, string, error) { return "alice", "expired", nil }
	type result struct {
		job Job
		err error
	}
	results := make(chan result, 8)
	start := make(chan struct{})
	for i := range 8 {
		go func() {
			<-start
			job, err := s.Deploy(ctx, op, fmt.Sprintf("988edb72-c3ae-4a4a-92cb-f1197b45f84%d", i), auth)
			results <- result{job, err}
		}()
	}
	close(start)
	var j Job
	for range 8 {
		result := <-results
		if result.err == nil {
			if j.ID != "" {
				t.Error("double deploy")
			}
			j = result.job
		} else if !errors.Is(result.err, ErrConflict) {
			t.Error(result.err)
		}
	}
	running, err := s.claim(ctx, func() {})
	if err != nil || running.ID != j.ID {
		t.Fatal(err)
	}
	if err = s.execute(ctx, running, func() error { t.Fatal("wrong runner"); return nil }); !errors.Is(err, ErrConflict) {
		t.Fatal("expired grant", err)
	}
	if err = s.update(ctx, j.ID, "running", 45); err != nil {
		t.Fatal(err)
	}
	s.store.Close()
	next := open(t, dir)
	if err = next.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := next.Latest(ctx, "alice")
	if err != nil || got == nil || got.Progress != 45 || got.State != "interrupted" {
		t.Fatal(got, err)
	}
	events, err := next.Replay(ctx, "alice", j.ID, 2)
	if err != nil || len(events) != 2 || events[0].Payload.Progress != 45 {
		t.Fatal(events, err)
	}
	if _, err = next.Replay(ctx, "other", j.ID, 0); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("leaked events")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.Stream(w, r, "alice", j.ID, func(context.Context, string, string) bool { return true })
	}))
	defer server.Close()
	for _, cursor := range []string{"2", "3"} {
		req, err := http.NewRequestWithContext(ctx, "GET", server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Last-Event-ID", cursor)
		client := server.Client()
		client.Timeout = 3 * time.Second
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		first, err := bufio.NewReader(resp.Body).ReadString('\n')
		resp.Body.Close()
		if err != nil || cursor == "2" && first != "id: 3\n" || cursor == "3" && first != "id: 4\n" {
			t.Fatal("SSE resume", first, err)
		}
	}
}

func open(t *testing.T, dir string) *Service {
	t.Helper()
	store, err := sqlite.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return New(store)
}

func enqueue(t *testing.T, s *Service, key string) Job {
	t.Helper()
	job, err := s.Enqueue(t.Context(), "alice", key, "files")
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestScopeAndCapacity(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state"))
	ctx := t.Context()
	job := enqueue(t, s, "once")
	if enqueue(t, s, "once") != job {
		t.Fatal("duplicate request")
	}
	if _, err := s.Enqueue(ctx, "alice", "once", "backup"); !errors.Is(err, ErrConflict) {
		t.Fatal("reused key accepted for another profile")
	}
	if err := s.Cancel(ctx, "bob", job.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cross-actor cancellation")
	}
	if _, err := s.Replay(ctx, "bob", job.ID, 0); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cross-actor replay")
	}
	for i := range 15 {
		enqueue(t, s, fmt.Sprint(i))
	}
	if _, err := s.Enqueue(ctx, "alice", "overflow", "files"); !errors.Is(err, ErrFull) {
		t.Fatal("queue limit")
	}
	for range 2 {
		if err := s.Cancel(ctx, "alice", job.ID); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Get(ctx, "alice", job.ID)
	if err != nil || got.Sequence != 2 || got.State != "cancelled" {
		t.Fatalf("cancel: %+v %v", got, err)
	}
}

func TestRestartAndRetry(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	s := open(t, dir)
	ctx := t.Context()
	job := enqueue(t, s, "initial")
	if _, err := s.claim(ctx, func() {}); err != nil {
		t.Fatal(err)
	}
	queued := enqueue(t, s, "pending")
	if err := s.store.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, dir)
	for range 2 {
		if err := s.Recover(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Get(ctx, "alice", job.ID)
	if err != nil || got.State != "interrupted" || got.Sequence != 3 {
		t.Fatalf("recovery: %+v %v", got, err)
	}
	if got, err := s.Get(ctx, "alice", queued.ID); err != nil || got != queued {
		t.Fatal("queued job changed")
	}
	if _, err := s.Retry(ctx, "bob", job.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cross-actor retry")
	}
	first, err := s.Retry(ctx, "alice", job.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Retry(ctx, "alice", job.ID)
	if err != nil || first != second || first.ID == job.ID {
		t.Fatal("duplicate retry")
	}
}

func TestBoundedReplay(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state"))
	ctx := t.Context()
	job := enqueue(t, s, "events")
	if _, err := s.claim(ctx, func() {}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 40; i++ {
		if err := s.update(ctx, job.ID, "running", i); err != nil {
			t.Fatal(err)
		}
	}
	events, err := s.Replay(ctx, "alice", job.ID, 1)
	if err != nil || len(events) != 1 || events[0].Type != "reset" || events[0].ID != 42 {
		t.Fatalf("stale cursor: %v %v", events, err)
	}
	events, err = s.Replay(ctx, "alice", job.ID, 10)
	if err != nil || len(events) != 32 || events[0].ID != 11 || events[31].Payload.Progress != 40 {
		t.Fatal("replay window")
	}
}

func TestStreamAndRunner(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state"))
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	job := enqueue(t, s, "active")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Stream(w, r, "alice", job.ID, func(context.Context, string, string) bool { return true })
	}))
	defer server.Close()
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Last-Event-ID", "1")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	expect := func(fragment string) {
		t.Helper()
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "data:") {
				if !strings.Contains(scanner.Text(), fragment) {
					t.Fatalf("expected %s: %s", fragment, scanner.Text())
				}
				return
			}
		}
		t.Fatalf("missing %s: %v", fragment, scanner.Err())
	}
	done := make(chan error, 1)
	go func() {
		done <- s.Run(ctx, func(task context.Context, _ protocol.Profile) error {
			<-task.Done()
			return task.Err()
		})
	}()
	expect(`"state":"running"`)
	if err := s.Cancel(ctx, "alice", job.ID); err != nil {
		t.Fatal(err)
	}
	expect(`"state":"cancelled"`)
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStreamAuthorization(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state"))
	job := enqueue(t, s, "private")
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	s.Stream(w, req, "alice", job.ID, nil)
	if w.Code != http.StatusForbidden || w.Body.Len() != 0 {
		t.Fatal("missing authorization")
	}
	if err := s.Cancel(t.Context(), "alice", job.ID); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	s.Stream(w, req, "alice", job.ID, func(context.Context, string, string) bool {
		return w.Body.Len() == 0
	})
	if !strings.Contains(w.Body.String(), "queued") || strings.Contains(w.Body.String(), "cancelled") {
		t.Fatal("revocation ignored during replay")
	}
}

func TestRunnerOutcomes(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	first := enqueue(t, s, "success")
	second, err := s.Enqueue(ctx, "alice", "failure", "system")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- s.Run(ctx, func(_ context.Context, profile protocol.Profile) error {
			if profile == "files" {
				return nil
			}
			return errors.New("worker unavailable")
		})
	}()
	for _, j := range []Job{first, second} {
		for {
			changed := s.watch()
			got, err := s.Get(ctx, "alice", j.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Sequence == 3 {
				if j.ID == first.ID && (got.State != "success" || got.Progress != 100) {
					t.Fatalf("unexpected success: %+v", got)
				}
				if j.ID == second.ID && got.State != "failed" {
					t.Fatalf("unexpected failure: %+v", got)
				}
				break
			}
			select {
			case <-changed:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
