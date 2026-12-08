// Command wget is a wget clone written in Go with no external dependencies.
//
// It supports single downloads, resuming, timestamping, recursive mirroring,
// page requisites, robots.txt, link conversion, retries and rate limiting.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/ernesto27/ai-tools/wget/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts, err := cli.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "wget: %v\nTry 'wget --help' for more options.\n", err)
		os.Exit(cli.ExitUsage)
	}
	if len(opts.URLs) == 0 && !opts.Help && !opts.Version {
		fmt.Fprint(os.Stdout, cli.Usage())
		os.Exit(cli.ExitOK)
	}
	os.Exit(cli.Run(ctx, opts, os.Stdout, os.Stderr))
}
