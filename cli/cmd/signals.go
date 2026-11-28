package main

import (
	"context"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
)

// escalatingSignals drains on the first SIGINT and cancels on the second, or on any other of
// signals. While termDrains is set (the server runs), a first SIGTERM drains like a first SIGINT.
// Once it cancels, signals get their default handling back, so a third SIGINT kills.
func escalatingSignals(ctx context.Context, termDrains *atomic.Bool, signals ...os.Signal) (context.Context, <-chan struct{}) {
	received := make(chan os.Signal, 1)
	signal.Notify(received, signals...)
	ctx, drain := escalate(ctx, received, termDrains)
	context.AfterFunc(ctx, func() { signal.Stop(received) })
	return ctx, drain
}

// escalate closes drain on the first signal that drains and cancels the ctx on the next signal,
// whatever it is, or on a first one that does not drain.
func escalate(ctx context.Context, signals <-chan os.Signal, termDrains *atomic.Bool) (context.Context, <-chan struct{}) {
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
				if draining || !drains(s, termDrains) {
					return
				}
				draining = true
				close(drain)
			}
		}
	}()
	return ctx, drain
}

func drains(s os.Signal, termDrains *atomic.Bool) bool {
	return s == os.Interrupt || (s == syscall.SIGTERM && termDrains != nil && termDrains.Load())
}
