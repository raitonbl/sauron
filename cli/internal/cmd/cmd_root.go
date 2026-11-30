// Package cmd is the command line: cobra commands that parse flags and render results; no behaviour lives here.
package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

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
			c.SetContext(withCommand(c.Context(), c.CommandPath()))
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

// The parameters read from the environment are cleared: an execution takes its own from its create
// request only. The work directory is made, so the web app starts with somewhere to list collections from.
func serverConfig(build config.BuildInfo, f configFlags) (config.Configuration, error) {
	cfg, err := f.load(build, config.Credentials, config.EngineSelected)
	if err != nil {
		return config.Configuration{}, err
	}
	cfg.Parameters = nil
	if err := os.MkdirAll(cfg.Web.WorkDirectory, 0o750); err != nil {
		return config.Configuration{}, fmt.Errorf("web.work_directory: the work directory cannot be made: %w", err)
	}
	return cfg, nil
}

type serveDeps struct {
	fx.In
	Server     *web.Server
	Executions service.ExecutionService
}

func serve(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, d *drain, opts ...fx.Option) error {
	return asFailure(execute(ctx, build, cfg, func(ctx context.Context, in serveDeps) error {
		return d.withActivity(Serving, func(stop <-chan struct{}) error {
			return serveWith(ctx, out, in.Server.URL(), stop, in.Executions)
		})
	}, fx.Options(newFxOption(asServer(), withStepGroups(d.stepGroups())), fx.Options(opts...))))
}

// Stops the executions once, on stop or on the end of ctx. Returns ctx's error when ctx has ended,
// even if stop was ready too; else Stop's error.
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
