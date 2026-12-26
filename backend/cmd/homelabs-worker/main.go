package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"homelabs/internal/platform/broker"
	"homelabs/internal/worker"
	"homelabs/internal/worker/protocol"
)

func main() {
	profile := flag.String("profile", "", "files, docker, database, backup, terminal, system")
	check := flag.Bool("check", false, "Check worker readiness as the panel account")
	flag.Parse()
	p := protocol.Profile(*profile)
	if !p.Valid() || flag.NArg() != 0 || os.Geteuid() == 0 {
		fmt.Fprintln(os.Stderr, "valid profile and non-root service account required")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *check {
		if broker.Check(ctx, p) != nil {
			fmt.Fprintln(os.Stderr, "worker unavailable")
			os.Exit(1)
		}
		fmt.Println("ready")
		return
	}
	if worker.Serve(ctx, p) != nil {
		fmt.Fprintln(os.Stderr, "worker startup or service failed")
		os.Exit(1)
	}
}
