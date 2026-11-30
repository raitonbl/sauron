package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/raitonbl/sauron/cli/internal/cmd"
)

// Handles signals for the life of the process: the default handling never comes back, so force
// decides how it ends.
func escalatingSignals(ctx context.Context, activity func() cmd.Activity, force func(), signals ...os.Signal) (context.Context, <-chan struct{}) {
	// Three is the most the escalation reads; Notify drops a signal the buffer has no room for.
	received := make(chan os.Signal, 3)
	signal.Notify(received, signals...)
	return escalate(ctx, received, activity, force)
}

// The first signal that drains under activity closes drain; the next, or a first one that does not
// drain, cancels ctx; one that finds ctx ended calls force.
func escalate(ctx context.Context, signals <-chan os.Signal, activity func() cmd.Activity, force func()) (context.Context, <-chan struct{}) {
	ctx, cancel := context.WithCancel(ctx)
	drain := make(chan struct{})
	go func() {
		defer cancel()
		draining := false
		for s := range signals {
			switch {
			case ctx.Err() != nil:
				force()
				return
			case draining || !drains(s, activity()):
				cancel()
			default:
				draining = true
				close(drain)
			}
		}
	}()
	return ctx, drain
}

func forcedExit(state *cmd.ProcessState) func() {
	return func() { killStepGroupsAndExit(state, statusSignalled) }
}

func drains(s os.Signal, a cmd.Activity) bool {
	switch a {
	case cmd.Serving:
		return s == os.Interrupt || s == syscall.SIGTERM
	case cmd.Running:
		return s == os.Interrupt
	default:
		return false
	}
}

func signalled(ctx context.Context, drain <-chan struct{}) bool {
	return ctx.Err() != nil || closed(drain)
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
