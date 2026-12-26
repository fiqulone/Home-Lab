package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"homelabs/internal/bootstrap"
	"homelabs/internal/modules/auth"
	"homelabs/internal/platform/config"
	"homelabs/internal/platform/secrets"
	"homelabs/internal/platform/sqlite"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		logger.Error("configuration rejected", "reason", err.Error())
		os.Exit(2)
	}
	if err := run(cfg, logger); err != nil {
		logger.Error("panel failed", "errorType", fmt.Sprintf("%T", err))
		os.Exit(1)
	}
}

func run(cfg config.Config, logger *slog.Logger) error {
	if cfg.Admin != "" || cfg.Enroll != "" || cfg.Recover != "" {
		return setup(cfg, logger)
	}
	if cfg.Rotate && (os.Geteuid() == 0 || os.Getuid() != os.Geteuid()) {
		return fmt.Errorf("service account required")
	}
	if cfg.Backup || cfg.Rotate {
		info, err := os.Lstat(filepath.Join(cfg.Dir, "panel.db"))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("existing panel database required")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := sqlite.Open(ctx, cfg.Dir)
	if err != nil {
		return err
	}
	defer store.Close()
	if cfg.Rotate {
		dir, err := os.Open(cfg.Dir)
		if err != nil {
			return err
		}
		defer dir.Close()
		if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return err
		}
		key, err := secrets.LoadTOTP()
		if err != nil {
			return err
		}
		next, err := secrets.LoadNext()
		if err != nil {
			return err
		}
		return auth.NewFactors(key).CheckKeys(ctx, store, next)
	}
	if cfg.Backup {
		path, err := store.Backup(ctx)
		if err == nil {
			fmt.Println(path)
		}
		return err
	}
	cancel()
	lifetime, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return bootstrap.Serve(lifetime, cfg, logger, store)
}
