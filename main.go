package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/cli"
)

func main() {
	os.Exit(run())
}

func run() int {
	// Ctrl-C (or SIGTERM) cancels the context: running HTTP requests are aborted and the open transaction is
	// rolled back. A second Ctrl-C terminates immediately.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	return cli.Execute(ctx, cli.BuildInfo{})
}
