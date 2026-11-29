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
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/service/execution"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const defaultRefresh = 60 * time.Second

var (
	// errScenariosFailed makes the command exit non-zero once the results are printed.
	errScenariosFailed = errors.New("one or more feature files did not pass")
	errNoReportDir     = errors.New("<report-dir> is empty: every run writes a report")
	errRefresh         = errors.New("--refresh must be greater than zero")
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
				return errRefresh
			}
			cfg, err := loadConfig(build, flags, config.Credentials, config.EngineSelected)
			if err != nil {
				return err
			}
			req := usecase.RunRequest{Path: args[0], ReportDir: args[1]}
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
	Run      usecase.UseCase[usecase.RunRequest, *usecase.RunResult]
	Mask     *config.SecretMask
}

// run's drain drains the run only while its use case runs: before, while the application
// starts, validates and configures the plugins, and after, while it stops, it cancels the command.
func run(ctx context.Context, out, errOut io.Writer, build config.BuildInfo, cfg config.Configuration, req usecase.RunRequest, refresh time.Duration, d *drain, opts ...fx.Option) error {
	opts = append(opts,
		usecase.NewRunFxOptions(),
		fx.Provide(usecase.NewValidateUseCase),
		scheduler.NewFxOptions(),
		fx.Provide(graphRunner),
		discovery.NewFxOptions(),
		execution.NewFxOptions(),
	)
	return app.Execute(ctx, build, cfg, func(ctx context.Context, deps runDeps) error {
		return runWith(ctx, out, errOut, deps, req, refresh, d)
	}, opts...)
}

// graphRunner is run's RunnerFactory: the graph's own runner, so the plugins launch once; the
// scheduler's configuration is the graph's, so cfg is ignored.
func graphRunner(r service.Runner) service.RunnerFactory {
	return func(ctx context.Context, _ config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		return r.Run(ctx, plan)
	}
}

// runWith refuses an invalid collection before anything starts; the lines go to errOut and the
// closing output to out, once the run has started.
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
	var result *usecase.RunResult
	err = d.whileRunning(false, func(stop <-chan struct{}) error {
		req.Drain = stop
		var runErr error
		result, runErr = deps.Run.Execute(ctx, req)
		return runErr
	})
	closing := printer.Closing()
	if closing == "" {
		return err
	}
	// No heartbeat may follow the closing output.
	printer.Close()
	var printErr error
	if _, werr := io.WriteString(out, deps.Mask.Mask(closing+"\nReport: "+req.ReportDir+"\n")); werr != nil {
		printErr = fmt.Errorf("print result: %w", werr)
	}
	switch {
	case err != nil || printErr != nil:
		return errors.Join(err, printErr)
	case result != nil && !result.Passed():
		return errScenariosFailed
	}
	return nil
}
