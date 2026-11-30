package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const defaultRefresh = 60 * time.Second

var (
	errScenariosFailed    = errors.New("one or more feature files did not pass")
	errNoReportDir        = errors.New("<report-dir> is empty: every run writes a report")
	errRefreshNotPositive = errors.New("--refresh must be greater than zero")
)

func newRunCmd(build config.BuildInfo, o options) *cobra.Command {
	var (
		refresh time.Duration
		flags   configFlags
	)
	c := &cobra.Command{
		Use:   "run <path> <report-dir>",
		Short: "Run the scenarios of a feature file (.feature) or of the feature files of a collection (a folder), and write their report to <report-dir>",
		Args: cobra.MatchAll(cobra.ExactArgs(2), func(_ *cobra.Command, args []string) error {
			if args[1] == "" {
				return errNoReportDir
			}
			return nil
		}),
		RunE: func(c *cobra.Command, args []string) error {
			if refresh <= 0 {
				return errRefreshNotPositive
			}
			cfg, err := flags.load(build, config.Credentials, config.EngineSelected)
			if err != nil {
				return err
			}
			req := usecase.RunRequest{Path: args[0], ReportDirectory: args[1]}
			return run(c.Context(), c.OutOrStdout(), c.ErrOrStderr(), build, cfg, req, refresh, o.drain)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindTarget(c.Flags(), build)
	flags.bindConcurrency(c.Flags())
	c.Flags().DurationVar(&refresh, "refresh", defaultRefresh, "the longest silence on the error output before a line saying how the run is doing")
	return c
}

type runDeps struct {
	fx.In
	Validate usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult]
	Run      usecase.UseCase[usecase.RunRequest, usecase.RunResult]
	Mask     *config.SecretMask
}

// Running is published only while the run use case executes: before and after it, a first signal
// cancels the command.
func run(ctx context.Context, out, errOut io.Writer, build config.BuildInfo, cfg config.Configuration, req usecase.RunRequest, refresh time.Duration, d *drain, opts ...fx.Option) error {
	return asFailure(execute(ctx, build, cfg, func(ctx context.Context, deps runDeps) error {
		return runWith(ctx, out, errOut, deps, req, refresh, d)
	}, fx.Options(newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(d.stepGroups())), fx.Options(opts...)), app.WithTracing()))
}

// Progress lines go to errOut; the closing line goes to out, once the run has started.
func runWith(ctx context.Context, out, errOut io.Writer, deps runDeps, req usecase.RunRequest, refresh time.Duration, d *drain) error {
	validation, err := deps.Validate.Execute(ctx, usecase.ValidateRequest{Path: req.Path})
	if err != nil {
		return err
	}
	if !validation.Valid() {
		return errors.Join(errInvalidFeatures, components.WriteValidation(errOut, validation))
	}
	printer := newRunPrinter(errOut, refresh, deps.Mask)
	defer printer.Close()
	req.Observers = []service.Observer{printer.Consume}
	var result usecase.RunResult
	err = d.withActivity(Running, func(stop <-chan struct{}) error {
		req.Drain = stop
		var runErr error
		result, runErr = deps.Run.Execute(ctx, req)
		return runErr
	})
	closing := printer.ClosingLine()
	if closing == "" {
		return err
	}
	// No heartbeat may follow the closing output.
	printer.Close()
	var printErr error
	if _, werr := io.WriteString(out, deps.Mask.Mask(closing+"\nReport: "+req.ReportDirectory+"\n")); werr != nil {
		printErr = fmt.Errorf("print result: %w", werr)
	}
	switch {
	case err != nil || printErr != nil:
		return errors.Join(err, printErr)
	case result.FinalState != service.ExecutionStateComplete:
		return errScenariosFailed
	}
	return nil
}
