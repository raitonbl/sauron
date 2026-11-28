// Package cmd is the command line: cobra commands that parse flags and render results; no behaviour lives here.
package cmd

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/server"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type options struct {
	drain      *drainSignal
	termDrains *atomic.Bool
}

type Option func(*options)

// WithDrain hands drain to every command built with this option. Closed while a run's use case
// runs, it drains that run: no further scenario starts. Closed at any other time, or in another
// command, nothing would drain, so it cancels the command.
func WithDrain(drain <-chan struct{}) Option {
	d := &drainSignal{closed: drain}
	return func(o *options) { o.drain = d }
}

// WithTermDrains shares flag with the signal handler: the server sets it while it runs, so that a
// first SIGTERM stops it cleanly, as a first Ctrl+C does.
func WithTermDrains(flag *atomic.Bool) Option {
	return func(o *options) { o.termDrains = flag }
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
	o := newOptions(opts)
	var flags configFlags
	c := &cobra.Command{
		Use:          appName,
		Short:        "Test CI/CD workflows with scenarios written in a closed Gherkin vocabulary",
		Long:         "Test CI/CD workflows with scenarios written in a closed Gherkin vocabulary.\n\nWith no command, starts the web app on a local address and prints its URL.",
		SilenceUsage: true,
		PersistentPreRun: func(c *cobra.Command, _ []string) {
			c.SetContext(o.drain.cancelOutsideRuns(app.WithCommand(c.Context(), c.CommandPath())))
		},
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := serverConfig(build, flags)
			if err != nil {
				return err
			}
			return serve(c.Context(), c.OutOrStdout(), build, cfg, o.drain, o.termDrains)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindRepository(c.Flags(), build)
	flags.bindEngine(c.Flags())
	c.AddCommand(
		NewRunCmd(build, opts...), NewValidateCmd(build), NewShowCmd(build), NewExportCmd(build), NewVersionCmd(build),
	)
	return c
}

// serverConfig clears the parameters config.Load reads from the environment: an execution takes
// its parameters from its create request only.
func serverConfig(build config.BuildInfo, f configFlags) (config.Configuration, error) {
	cfg, err := loadConfig(build, f, config.Credentials, config.EngineSelected)
	if err != nil {
		return config.Configuration{}, err
	}
	cfg.Parameters = nil
	return cfg, nil
}

// serve runs inside drain.whileRunning, so a first Ctrl+C reaches serveWith instead of cancelling
// the command; termDrains, set meanwhile, makes a first SIGTERM do the same.
func serve(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, drain *drainSignal, termDrains *atomic.Bool, opts ...fx.Option) error {
	opts = append([]fx.Option{
		usecase.NewServerFxOptions(),
		discovery.NewFxOptions(),
		fx.Provide(newExecutionLauncher),
		fx.Provide(func(m *config.SecretMask) server.Mask { return m.Mask }),
		server.NewFxOptions(),
	}, opts...)
	return app.Execute(ctx, build, cfg, func(ctx context.Context, in struct {
		fx.In
		Server *server.Server
		Stop   usecase.StopExecutions
	},
	) error {
		return drain.whileRunning(func() error {
			if termDrains != nil {
				termDrains.Store(true)
				defer termDrains.Store(false)
			}
			return serveWith(ctx, out, in.Server.URL(), drain.channel(), in.Stop)
		})
	}, opts...)
}

// serveWith prints url and waits. On stop it stops the executions and returns nil once they have
// finished; a ctx that ends first (a second signal) returns its error.
func serveWith(ctx context.Context, out io.Writer, url string, stop <-chan struct{}, stopExecutions usecase.StopExecutions) error {
	if _, err := io.WriteString(out, url+"\n"); err != nil {
		return fmt.Errorf("print address: %w", err)
	}
	select {
	case <-stop:
		if err := stopExecutions(ctx); err != nil {
			return fmt.Errorf("shut down: %w", err)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("serve: %w", ctx.Err())
	}
}
