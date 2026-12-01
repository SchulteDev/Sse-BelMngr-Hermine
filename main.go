// Command Sse-BelMngr-Hermine analyzes local invoices with Azure AI Document Intelligence and imports them into
// the BelegManager of SteuerSparErklärung.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/cli"
)

var version, commit, date = "dev", "", "" //nolint:gochecknoglobals // set by GoReleaser via -ldflags -X

func main() {
	os.Exit(run())
}

func run() int {
	// Stopping on cancel restores the default signal handling, so a second Ctrl-C terminates immediately.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	info := cli.BuildInfo{Version: version, Commit: commit, Date: date}.WithModuleBuildInfo()

	return cli.Execute(ctx, info, os.Args[1:], os.Stdout, os.Stderr)
}
