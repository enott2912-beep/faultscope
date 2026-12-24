package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/enott2912-beep/faultscope/internal/app"
	mcpserver "github.com/enott2912-beep/faultscope/internal/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx)
	stop()
	os.Exit(code)
}

func run(ctx context.Context) int {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		return mcpserver.Run(ctx, os.Args[2:], os.Stdout, os.Stderr)
	}
	return app.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}
