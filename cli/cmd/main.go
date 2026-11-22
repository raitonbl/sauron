package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/delfimarime/sauron/cli/internal/cmd"
)

var (
	AppHash    = "none"
	AppName    = "sauron"
	AppVersion = "dev"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Once the first signal cancels the run, the default handling returns so a second one kills.
	go func() {
		<-ctx.Done()
		stop()
	}()
	err := cmd.New(AppName, AppVersion, AppHash).ExecuteContext(ctx)
	stop()
	if err != nil {
		os.Exit(1)
	}
}
