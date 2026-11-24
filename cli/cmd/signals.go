package main

import (
	"context"
	"os"
	"os/signal"
)

// escalatingSignals drains on the first SIGINT and cancels on the second, or on any other of
// signals. Once it cancels, signals get their default handling back, so a third SIGINT kills.
func escalatingSignals(ctx context.Context, signals ...os.Signal) (context.Context, <-chan struct{}) {
	received := make(chan os.Signal, 1)
	signal.Notify(received, signals...)
	ctx, drain := escalate(ctx, received)
	context.AfterFunc(ctx, func() { signal.Stop(received) })
	return ctx, drain
}

// escalate closes drain on the first os.Interrupt of signals and cancels the ctx on the next
// signal, whatever it is, or on the first that is not os.Interrupt.
func escalate(ctx context.Context, signals <-chan os.Signal) (context.Context, <-chan struct{}) {
	ctx, cancel := context.WithCancel(ctx)
	drain := make(chan struct{})
	go func() {
		defer cancel()
		draining := false
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-signals:
				if s != os.Interrupt || draining {
					return
				}
				draining = true
				close(drain)
			}
		}
	}()
	return ctx, drain
}
