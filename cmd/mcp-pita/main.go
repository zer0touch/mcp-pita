// Command mcp-pita provides the CLI, HTTP/Web UI server, and MCP server entrypoint.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/zer0touch/mcp-pita/internal/cli"
)

// Build metadata injected via -ldflags.
var (
	Version string
	Commit  string
	Date    string
)

func main() {
	if Version != "" {
		cli.Version = Version
	}
	if Commit != "" {
		cli.Commit = Commit
	}
	if Date != "" {
		cli.Date = Date
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Exit(cli.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
