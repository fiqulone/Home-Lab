package bootstrap

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"homelabs/internal/httpapi"
	"homelabs/internal/modules/jobs"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/platform/broker"
	"homelabs/internal/platform/config"
	"homelabs/internal/platform/sqlite"
)

type serverErrors struct{ logger *slog.Logger }

func (s serverErrors) Write(p []byte) (int, error) {
	s.logger.Error("http server error")
	return len(p), nil
}

func Serve(ctx context.Context, cfg config.Config, logger *slog.Logger, store *sqlite.Store) error {
	dir, err := os.Open(cfg.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	path := filepath.Join(cfg.Dir, "health.sock")
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	local, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer local.Close()
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	web, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer web.Close()
	queue := jobs.New(store)
	var access net.Listener
	var handler http.Handler
	if cfg.Access {
		access, handler, err = accessSocket(store, queue, cfg.Dir)
		if err != nil {
			return err
		}
		defer access.Close()
	}
	if err := queue.Recover(ctx); err != nil {
		return err
	}
	runner, stopRunner := context.WithCancel(ctx)
	defer stopRunner()
	archivesDone := make(chan struct{})
	if cfg.Access {
		archives := sessions.New(store, nil)
		interrupted, e := archives.RecoverArchives(ctx)
		if e != nil {
			return e
		}
		if interrupted {
			logger.Warn("archive job interrupted")
		}
		go func() {
			defer close(archivesDone)
			archives.ScheduleArchives(runner, broker.Snapshot, func() { logger.Error("scheduled backup failed; check archive jobs") })
		}()
	} else {
		close(archivesDone)
	}
	runnerDone := make(chan error, 1)
	go func() { runnerDone <- queue.Run(runner, broker.Check) }()
	done := make(chan error, 3)
	start := func(listener net.Listener, handler http.Handler) *http.Server {
		server := &http.Server{
			Handler:           httpapi.Logged(logger, handler),
			ErrorLog:          log.New(serverErrors{logger}, "", 0),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       time.Minute,
			MaxHeaderBytes:    32 << 10,
		}
		if listener == access {
			server.BaseContext = func(net.Listener) context.Context { return runner }
		}
		go func() { done <- server.Serve(listener) }()
		return server
	}
	panel := start(web, httpapi.Router())
	health := start(local, httpapi.Health(store.Check))
	servers := []*http.Server{panel, health}
	if access != nil {
		servers = append(servers, start(access, handler))
	}
	logger.Info("panel started")
	select {
	case <-ctx.Done():
	case err = <-done:
	case err = <-runnerDone:
		runnerDone = nil
	}
	stopRunner()
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.Shutdown)
	defer cancel()
	stopped := make(chan error, len(servers))
	for _, server := range servers {
		go func() {
			stopErr := server.Shutdown(shutdown)
			if stopErr != nil {
				stopErr = errors.Join(stopErr, server.Close())
			}
			stopped <- stopErr
		}()
	}
	for range servers {
		err = errors.Join(err, <-stopped)
	}
	if runnerDone != nil {
		if runErr := <-runnerDone; runErr != nil && !errors.Is(runErr, context.Canceled) {
			err = errors.Join(err, runErr)
		}
	}
	<-archivesDone
	logger.Info("panel stopped")
	return err
}
