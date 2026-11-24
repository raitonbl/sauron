package main

import (
	"context"
	"os"
	"syscall"

	"github.com/delfimarime/sauron/cli/internal/cmd"
)

var (
	AppHash    = "none"
	AppName    = "sauron"
	AppVersion = "dev"
)

func main() {
	ctx, drain := escalatingSignals(context.Background(), os.Interrupt, syscall.SIGTERM)
	if err := cmd.New(AppName, AppVersion, AppHash, cmd.WithDrain(drain)).ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}
