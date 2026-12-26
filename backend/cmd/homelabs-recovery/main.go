package main

import (
	"context"
	"fmt"
	"os"
	"syscall"
	"time"

	"homelabs/internal/worker/docker"
	"homelabs/internal/worker/recovery"
	"homelabs/internal/worker/system"
)

func run() error {
	if len(os.Args) != 2 || os.Getuid() != os.Geteuid() {
		return recovery.ErrDenied
	}
	mode := os.Args[1]
	if mode == "console" && os.Geteuid() != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 130*time.Second)
		defer cancel()
		return docker.ServeConsole(ctx, os.Stdin, os.Stdout)
	}
	if mode == "deploy" && os.Geteuid() != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		return docker.ServeDeploy(ctx, os.Stdin, os.Stdout)
	}
	if mode == "ports" && os.Geteuid() != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		return docker.Ports(ctx, os.Stdout)
	}
	if !(mode == "recovery" && os.Geteuid() == 0 || mode == "resume" && os.Geteuid() != 0) {
		return recovery.ErrDenied
	}
	dir, err := os.Open("/run/homelabs-" + mode)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	p, err := recovery.Config()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if mode == "recovery" {
		return system.Recover(ctx, p)
	}
	return docker.Resume(ctx, p)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "recovery unavailable")
		os.Exit(1)
	}
}
