package config

import (
	"errors"
	"flag"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"time"
)

type Config struct {
	Dir      string
	Address  string
	Access   bool
	Backup   bool
	Rotate   bool
	Admin    string
	Enroll   string
	Recover  string
	Shutdown time.Duration
}

func Parse(args []string) (Config, error) {
	var cfg Config
	flags := flag.NewFlagSet("homelabs", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&cfg.Dir, "state-dir", "", "Absolute private directory")
	flags.StringVar(&cfg.Address, "listen", "127.0.0.1:8080", "Loopback address")
	flags.BoolVar(&cfg.Backup, "backup-panel", false, "Create a local snapshot and exit")
	flags.BoolVar(&cfg.Rotate, "rotate-key", false, "Rotate the TOTP credential offline")
	flags.BoolVar(&cfg.Access, "access", false, "Enable private authentication socket for Nginx")
	flags.StringVar(&cfg.Admin, "setup-admin", "", "Create the first administrator from a local terminal")
	flags.StringVar(&cfg.Enroll, "enroll-mfa", "", "Enroll a local account in TOTP")
	flags.StringVar(&cfg.Recover, "recover-mfa", "", "Replace TOTP using a recovery code")
	flags.DurationVar(&cfg.Shutdown, "shutdown-timeout", 10*time.Second, "Graceful shutdown limit")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return cfg, errors.New("invalid arguments")
	}
	modes := 0
	empty := false
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "setup-admin", "enroll-mfa", "recover-mfa":
			empty = empty || f.Value.String() == ""
			modes++
		}
	})
	if cfg.Rotate {
		modes++
	}
	if empty || modes > 1 || cfg.Backup && modes > 0 || cfg.Access && (modes > 0 || cfg.Backup) {
		return cfg, errors.New("conflicting modes")
	}
	addr, err := netip.ParseAddrPort(cfg.Address)
	if err != nil || !addr.Addr().IsLoopback() || addr.Addr().Zone() != "" || addr.Port() == 0 {
		return cfg, errors.New("invalid loopback address")
	}
	if cfg.Shutdown < time.Second || cfg.Shutdown > time.Minute {
		return cfg, errors.New("invalid shutdown timeout")
	}
	if cfg.Dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return cfg, errors.New("missing home directory")
		}
		cfg.Dir = filepath.Join(home, ".local", "state", "homelabs")
	}
	if !filepath.IsAbs(cfg.Dir) || filepath.Clean(cfg.Dir) != cfg.Dir || cfg.Dir == "/" {
		return cfg, errors.New("invalid state directory")
	}
	if !cfg.Backup && len(filepath.Join(cfg.Dir, "health.sock")) > 107 {
		return cfg, errors.New("socket path too long")
	}
	return cfg, nil
}
