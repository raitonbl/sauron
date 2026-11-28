// Package cmd is the command line: cobra commands that parse flags and render results; no behaviour lives here.
package cmd

import (
	"context"
	"sync/atomic"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type options struct {
	drain *drainSignal
}

type Option func(*options)

// WithDrain hands drain to every command built with this option. Closed while a run's use case
// runs, it drains that run: no further scenario starts. Closed at any other time, or in another
// command, nothing would drain, so it cancels the command.
func WithDrain(drain <-chan struct{}) Option {
	d := &drainSignal{closed: drain}
	return func(o *options) { o.drain = d }
}

func newOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// drainSignal is the drain of WithDrain, nil without it, shared by the commands it is given to.
type drainSignal struct {
	closed  <-chan struct{}
	running atomic.Bool
}

// channel is the drain for a run's request, nil when there is none: that run never drains.
func (d *drainSignal) channel() <-chan struct{} {
	if d == nil {
		return nil
	}
	return d.closed
}

// whileRunning calls run, the use case of a run, which the drain drains.
func (d *drainSignal) whileRunning(run func() error) error {
	if d == nil {
		return run()
	}
	d.running.Store(true)
	defer d.running.Store(false)
	return run()
}

// cancelOutsideRuns gives a ctx that ends with ctx, or once the drain closes while no run's
// use case runs. Its watcher exits with the ctx.
func (d *drainSignal) cancelOutsideRuns(ctx context.Context) context.Context {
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

func New(appName, appVersion, appHash string, opts ...Option) *cobra.Command {
	build := config.BuildInfo{Name: appName, Version: appVersion, Hash: appHash}
	drain := newOptions(opts).drain
	c := &cobra.Command{
		Use:          appName,
		Short:        "Test CI/CD workflows with scenarios written in a closed Gherkin vocabulary",
		SilenceUsage: true,
		PersistentPreRun: func(c *cobra.Command, _ []string) {
			c.SetContext(drain.cancelOutsideRuns(app.WithCommand(c.Context(), c.CommandPath())))
		},
	}
	c.AddCommand(
		NewRunCmd(build, opts...), NewValidateCmd(build), NewShowCmd(build), NewExportCmd(build), NewVersionCmd(build),
	)
	return c
}
