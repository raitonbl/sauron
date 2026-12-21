package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

const defaultRefresh = 60 * time.Second

var (
	errScenariosFailed    = errors.New("one or more feature files did not pass")
	errRunCancelled       = errors.New("the execution was cancelled")
	errRunErrored         = errors.New("the execution errored")
	errNoReportDir        = errors.New("<report-dir> is empty: every run writes a report")
	errRefreshNotPositive = errors.New("--refresh must be greater than zero")
)

func newRunCmd(build config.BuildInfo, o options) *cobra.Command {
	var (
		refresh time.Duration
		name    string
		flags   configFlags
		source  runSource
	)
	c := &cobra.Command{
		Use:   "run [--type local|git] <path|uri> [<report-dir>]",
		Short: "Run the scenarios of a feature file (.feature), of the feature files of a project (a folder) or of a Git repository, and write their report to <report-dir>, or to a new temporary folder without one",
		Args: cobra.MatchAll(cobra.RangeArgs(1, 2), func(_ *cobra.Command, args []string) error {
			if len(args) == 2 && args[1] == "" {
				return errNoReportDir
			}
			return nil
		}),
		RunE: func(c *cobra.Command, args []string) (err error) {
			if refresh <= 0 {
				return errRefreshNotPositive
			}
			if err := source.check(args[0]); err != nil {
				return err
			}
			cfg, err := flags.load(build, config.Credentials, config.EngineSelected, runtime.CommitMessageRenders)
			if err != nil {
				return err
			}
			src, err := source.open(c.Context(), cfg, args[0], o.openLocal, o.openGit)
			if err != nil {
				return asFailure(maskBeforeGraph(cfg, err))
			}
			defer func() { err = closeSource(cfg, src, err) }()
			// Before the graph is built: the scenarios read the parameters, a preset's filled once, here, with the
			// execution's date, pinned now for every step too.
			cfg.Date = time.Now().UTC()
			src.FillPresets(c.Context(), runtime.NewPresetResolver(cfg))
			cfg.Parameters, cfg.PresetParameters = src.ParameterValues(cfg.Parameters), src.PresetParameterValues(cfg.Parameters)
			req := executionusecase.RunRequest{Path: args[0], Source: src, Scenario: source.selection(args[0]), Name: name}
			if len(args) == 2 {
				req.ReportDirectory = args[1]
			}
			return run(c.Context(), c.OutOrStdout(), c.ErrOrStderr(), build, cfg, req, refresh, o.drain, o.runGraph...)
		},
	}
	source.bind(c.Flags())
	flags.bindSource(c.Flags(), build)
	flags.bindHome(c.Flags(), build)
	flags.bindTarget(c.Flags(), build)
	flags.bindConcurrency(c.Flags())
	c.Flags().StringVar(&name, "name", "", "the execution's name, which a commit message may hold; the last element of <path>'s absolute path without it (of the sub-path or the URI with --type git)")
	c.Flags().DurationVar(&refresh, "refresh", defaultRefresh, "the longest silence on the error output before a line saying how the run is doing")
	return c
}

type runDeps struct {
	fx.In
	Validate appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
	Run      appusecase.UseCase[executionusecase.RunRequest, executionusecase.RunResult]
	Mask     *config.SecretMask
	Cfg      config.Configuration
}

// A first signal cancels the command, and the run with it: the run ends cancelled.
func run(ctx context.Context, out, errOut io.Writer, build config.BuildInfo, cfg config.Configuration, req executionusecase.RunRequest, refresh time.Duration, d *drain, opts ...fx.Option) error {
	return asErrored(execute(ctx, build, cfg, func(ctx context.Context, deps runDeps) error {
		return runWith(ctx, out, errOut, deps, req, refresh)
	}, fx.Options(newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(d.stepGroups())), fx.Options(opts...)), app.WithTracing()))
}

// Progress lines go to errOut; the closing line goes to out, once the run has started. Without a report directory,
// it makes a temporary one, announces it on errOut, and removes it when the run never started.
func runWith(ctx context.Context, out, errOut io.Writer, deps runDeps, req executionusecase.RunRequest, refresh time.Duration) error {
	validation, err := deps.Validate.Execute(ctx, executionusecase.ValidateRequest{Source: req.Source, Scenario: req.Scenario})
	if err != nil {
		return err
	}
	if !validation.Valid() {
		return asFailure(errors.Join(errInvalidFeatures, components.WriteValidation(errOut, validation)))
	}
	made := req.ReportDirectory == ""
	if made {
		if req.ReportDirectory, err = os.MkdirTemp("", deps.Cfg.ReportDirectoryPattern()); err != nil {
			return fmt.Errorf("report directory: %w", err)
		}
		// Announced before the run, so a run that fails midway has still said where its report is.
		if _, werr := io.WriteString(errOut, deps.Mask.Mask("Report: "+req.ReportDirectory+"\n")); werr != nil {
			return errors.Join(fmt.Errorf("print report directory: %w", werr), removeReportDirectory(req.ReportDirectory))
		}
	}
	printer := newRunPrinter(errOut, refresh, deps.Mask)
	defer printer.Close()
	req.Observers = []service.Observer{printer.Consume}
	result, err := deps.Run.Execute(ctx, req)
	closing := printer.ClosingLine()
	if closing == "" {
		if made {
			return errors.Join(err, removeReportDirectory(req.ReportDirectory))
		}
		return err
	}
	// No heartbeat may follow the closing output.
	printer.Close()
	var printErr error
	if _, werr := io.WriteString(out, deps.Mask.Mask(closing+"\nExecution: "+result.ExecutionID+"\nReport: "+req.ReportDirectory+"\n")); werr != nil {
		printErr = fmt.Errorf("print result: %w", werr)
	}
	if err != nil || printErr != nil {
		return errors.Join(err, printErr)
	}
	return outcomeError(result.FinalState)
}

func removeReportDirectory(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove report directory: %w", err)
	}
	return nil
}

// The run's final state as its exit: nil when it passed.
func outcomeError(state model.ExecutionState) error {
	switch state {
	case model.ExecutionStateComplete:
		return nil
	case model.ExecutionStateStopped:
		return asCancelled(errRunCancelled)
	case model.ExecutionStateErrored:
		return asErrored(errRunErrored)
	default:
		return asFailure(errScenariosFailed)
	}
}
