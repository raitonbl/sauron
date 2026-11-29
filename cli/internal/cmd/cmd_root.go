// Package cmd is the command line: cobra commands that parse flags and render results; no behaviour lives here.
package cmd

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
	"github.com/raitonbl/sauron/cli/internal/usecase"
	"github.com/raitonbl/sauron/cli/internal/web"
)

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
			return serve(c.Context(), c.OutOrStdout(), build, cfg, o.drain)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindRepository(c.Flags(), build)
	flags.bindEngine(c.Flags())
	c.AddCommand(
		newRunCmd(build, o), newValidateCmd(build), newShowCmd(build), newExportCmd(build), newVersionCmd(build),
	)
	return c
}

// serverConfig clears the parameters config.Load reads from the environment: an execution takes
// its parameters from its create request only.
func serverConfig(build config.BuildInfo, f configFlags) (config.Configuration, error) {
	cfg, err := f.load(build, config.Credentials, config.EngineSelected)
	if err != nil {
		return config.Configuration{}, err
	}
	cfg.Parameters = nil
	return cfg, nil
}

// serve: the first signal reaches serveWith instead of cancelling, and a first SIGTERM does the same while it runs.
func serve(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, d *drain, opts ...fx.Option) error {
	opts = append([]fx.Option{
		usecase.NewServerFxOptions(),
		discovery.NewFxOptions(),
		scheduler.NewFxOptions(),
		fx.Provide(newRunnerFactory),
		fx.Provide(func(m *config.SecretMask) web.Mask { return m.Mask }),
		web.NewFxOptions(),
	}, opts...)
	return app.Execute(ctx, build, cfg, func(ctx context.Context, in struct {
		fx.In
		Server     *web.Server
		Executions service.ExecutionService
	},
	) error {
		return d.whileRunning(true, func(stop <-chan struct{}) error {
			return serveWith(ctx, out, in.Server.URL(), stop, in.Executions)
		})
	}, opts...)
}

// serveWith prints url and waits. On stop it stops the executions and returns nil once they have
// finished; a ctx that ends first (a second signal) cancels them and returns its error.
func serveWith(ctx context.Context, out io.Writer, url string, stop <-chan struct{}, executions service.ExecutionService) error {
	if _, err := io.WriteString(out, url+"\n"); err != nil {
		return fmt.Errorf("print address: %w", err)
	}
	select {
	case <-stop:
		if err := executions.Stop(ctx); err != nil {
			return fmt.Errorf("shut down: %w", err)
		}
		return nil
	case <-ctx.Done():
		// The ended ctx makes Stop cancel every execution and return at once; the graph's stop waits
		// for them, within its deadline.
		_ = executions.Stop(ctx)
		return fmt.Errorf("serve: %w", ctx.Err())
	}
}
