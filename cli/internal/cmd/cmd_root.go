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
			c.SetContext(app.WithCommand(c.Context(), c.CommandPath()))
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

type serveDeps struct {
	fx.In
	Server     *web.Server
	Executions service.ExecutionService
}

// serve: while it serves, a first SIGINT or SIGTERM reaches serveWith instead of cancelling.
func serve(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, d *drain, opts ...fx.Option) error {
	return ran(app.Execute(ctx, build, cfg, func(ctx context.Context, in serveDeps) error {
		return d.whileRunning(Serving, func(stop <-chan struct{}) error {
			return serveWith(ctx, out, in.Server.URL(), stop, in.Executions)
		})
	}, fx.Options(serverGraph(d.groups()), fx.Options(opts...))))
}

// serveWith prints url, waits for stop or the end of ctx, then stops the executions once. It returns
// ctx's error when ctx has ended (a second signal, or a stop and an ended ctx both ready), else Stop's
// error, else nil.
func serveWith(ctx context.Context, out io.Writer, url string, stop <-chan struct{}, executions service.ExecutionService) error {
	if _, err := io.WriteString(out, url+"\n"); err != nil {
		return fmt.Errorf("print address: %w", err)
	}
	select {
	case <-stop:
	case <-ctx.Done():
	}
	stopErr := executions.Stop(ctx)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if stopErr != nil {
		return fmt.Errorf("shut down: %w", stopErr)
	}
	return nil
}
