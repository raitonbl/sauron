package cmd

import (
	"context"
	"sync/atomic"
)

// drain is WithDrain's, shared by every command New builds; nil is "no drain".
type drain struct {
	closed     <-chan struct{}
	running    atomic.Bool
	termDrains *atomic.Bool
}

// cancelOutsideRuns gives a ctx that ends with ctx, or once the drain closes while no run is
// marked. Its watcher exits with the ctx.
func (d *drain) cancelOutsideRuns(ctx context.Context) context.Context {
	if d == nil {
		return ctx
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-d.closed:
			if !d.running.Load() {
				cancel()
			}
		case <-ctx.Done():
		}
	}()
	return ctx
}

// whileRunning marks a run, sets the SIGTERM flag when sigterm, and hands run the drain channel;
// both marks are cleared when run returns. Without a drain, run gets a nil channel and never drains.
func (d *drain) whileRunning(sigterm bool, run func(stop <-chan struct{}) error) error {
	if d == nil {
		return run(nil)
	}
	d.running.Store(true)
	defer d.running.Store(false)
	if sigterm && d.termDrains != nil {
		d.termDrains.Store(true)
		defer d.termDrains.Store(false)
	}
	return run(d.closed)
}
