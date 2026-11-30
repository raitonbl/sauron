package main

import (
	"context"
	"os"
	"syscall"

	"github.com/raitonbl/sauron/cli/internal/cmd"
)

var (
	AppHash    = "none"
	AppName    = "sauron"
	AppVersion = "dev"
)

func main() {
	var state cmd.State
	ctx, drain := escalatingSignals(context.Background(), state.Load, forcedExit(&state), os.Interrupt, syscall.SIGTERM)
	err := cmd.New(AppName, AppVersion, AppHash, cmd.WithDrain(drain, &state)).ExecuteContext(ctx)
	if status := exitStatus(err, signalled(ctx, drain)); status != 0 {
		exit(&state, status)
	}
}
