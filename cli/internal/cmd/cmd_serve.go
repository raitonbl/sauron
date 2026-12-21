package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/console/server"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/browser"
)

func newServeCmd(build config.BuildInfo, o options) *cobra.Command {
	var flags configFlags
	var noBrowser bool
	c := &cobra.Command{
		Use:   "serve",
		Short: "Start the web app and the web API the other commands ask",
		Long:  "Start the web app on 127.0.0.1, on port 7878 unless --port or web.port says otherwise, print its URL and open it in the default browser.\n\nThe other commands reach it at that address, or at the one --server names.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) (err error) {
			flags.hasPort = c.Flags().Changed("port")
			cfg, err := serverConfig(build, flags)
			if err != nil {
				return err
			}
			// The server is home's one writer for its whole life.
			lock, err := lockHome(cfg.Home, "serve")
			if err != nil {
				return asErrored(err)
			}
			defer func() { err = errors.Join(err, asErrored(lock.release())) }()
			open := o.openBrowser
			switch {
			case noBrowser:
				open = nil
			case open == nil:
				open = func(url string) error { return browser.Open(url, build.EnvPrefix()) }
			}
			return serve(c.Context(), c.OutOrStdout(), build, cfg, o.drain, open)
		},
	}
	c.Flags().BoolVar(&noBrowser, "no-browser", false, "print the web app's URL without opening it in the default browser")
	flags.bindPort(c.Flags())
	flags.bindSource(c.Flags(), build)
	flags.bindHome(c.Flags(), build)
	flags.bindRepository(c.Flags(), build)
	flags.bindEngine(c.Flags())
	return c
}

// The parameters read from the environment are cleared: an execution takes its own from its create
// request only. Home's projects and executions folders are made, so the web app starts with somewhere to list from.
func serverConfig(build config.BuildInfo, f configFlags) (config.Configuration, error) {
	cfg, err := f.load(build, config.Credentials, config.EngineSelected, runtime.CommitMessageRenders)
	if err != nil {
		return config.Configuration{}, err
	}
	cfg.Parameters = nil
	for _, dir := range []string{"projects", "executions"} {
		if err := os.MkdirAll(filepath.Join(cfg.Home, dir), 0o750); err != nil {
			return config.Configuration{}, asErrored(fmt.Errorf("home: %s cannot be made: %w", dir, err))
		}
	}
	return cfg, nil
}

type serveDeps struct {
	fx.In
	Server     *server.Server
	Executions service.ExecutionService
	Logger     *zap.Logger
}

// A nil openBrowser opens no browser; one that fails is a warning. A port in use fails the command: the address
// stays the one the user bookmarked, so there is no fallback to another port.
func serve(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, d *drain, openBrowser func(url string) error, opts ...fx.Option) error {
	err := execute(ctx, build, cfg, func(ctx context.Context, in serveDeps) error {
		var browse func(url string)
		if openBrowser != nil {
			browse = func(url string) {
				if err := openBrowser(url); err != nil {
					in.Logger.Warn("the browser cannot be opened: open the printed address", zap.Error(err))
				}
			}
		}
		return d.withActivity(Serving, func(stop <-chan struct{}) error {
			return serveWith(ctx, out, in.Server.URL(), stop, in.Executions, browse)
		})
	}, fx.Options(newFxOption(asServer(), withStepGroups(d.stepGroups())), fx.Options(opts...)))
	if errors.Is(err, syscall.EADDRINUSE) {
		err = fmt.Errorf("the web app cannot start: port %d of 127.0.0.1 is in use; choose another with --port or web.port: %w", cfg.Web.Port, err)
	}
	return asErrored(err)
}

// Prints url, then hands it to browse unless browse is nil. Stops the executions once, on stop or on the end of
// ctx. Returns ctx's error when ctx has ended, even if stop was ready too; else Stop's error.
func serveWith(ctx context.Context, out io.Writer, url string, stop <-chan struct{}, executions service.ExecutionService, browse func(url string)) error {
	if _, err := io.WriteString(out, url+"\n"); err != nil {
		return fmt.Errorf("print address: %w", err)
	}
	if browse != nil {
		browse(url)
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
