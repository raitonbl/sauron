package main

import (
	"context"
	"os"
	"sync/atomic"
	"syscall"

	"github.com/raitonbl/sauron/cli/internal/cmd"
)

var (
	AppHash    = "none"
	AppName    = "sauron"
	AppVersion = "dev"
)

func main() {
	var termDrains atomic.Bool
	ctx, drain := escalatingSignals(context.Background(), &termDrains, os.Interrupt, syscall.SIGTERM)
	if err := cmd.New(AppName, AppVersion, AppHash, cmd.WithDrain(drain), cmd.WithTermDrains(&termDrains)).ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}
