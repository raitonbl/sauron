package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/raitonbl/sauron/cli/internal/cmd"
)

// escalatingSignals drains on the first of signals that drains under activity, cancels on the next,
// or on a first one that does not drain, and forces on the one after the cancel. It handles signals
// for the life of the process: the default handling never comes back, so force decides how it ends.
func escalatingSignals(ctx context.Context, activity func() cmd.Activity, force func(), signals ...os.Signal) (context.Context, <-chan struct{}) {
	// Three is the most the escalation reads; Notify drops a signal the buffer has no room for.
	received := make(chan os.Signal, 3)
	signal.Notify(received, signals...)
	return escalate(ctx, received, activity, force)
}

// escalate closes drain on the first signal that drains under activity, cancels the ctx on the
// next signal, whatever it is, or on a first one that does not drain, and calls force on a signal
// that finds the ctx ended. It returns once it forced, or once signals is closed.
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

func forcedExit(state *cmd.State) func() {
	return func() { exit(state, statusSignalled) }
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

// signalled reports whether a signal reached the command: the ctx has ended or drain is closed.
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
