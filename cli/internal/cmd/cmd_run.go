package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app"
	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service/discovery"
	"github.com/delfimarime/sauron/cli/internal/service/execution"
	"github.com/delfimarime/sauron/cli/internal/usecase"
)

var (
	// errScenariosFailed makes the command exit non-zero once the results are printed.
	errScenariosFailed = errors.New("one or more feature files did not pass")
	errNoReportDir     = errors.New("<report-dir> is empty: every run writes a report")
)

func NewRunCmd(build config.BuildInfo, opts ...Option) *cobra.Command {
	var (
		progress string
		flags    configFlags
	)
	o := newOptions(opts)
	c := &cobra.Command{
		Use:   "run <path> <report-dir>",
		Short: "Run the scenarios of a feature file (.feature) or of the feature files of a book (a folder), and write their report to <report-dir>",
		Args: cobra.MatchAll(cobra.ExactArgs(2), func(_ *cobra.Command, args []string) error {
			if args[1] == "" {
				return errNoReportDir
			}
			return nil
		}),
		RunE: func(c *cobra.Command, args []string) error {
			monitor, err := newProgressTableMonitor(progress, c.ErrOrStderr(), terminalSize(c.ErrOrStderr()))
			if err != nil {
				return err
			}
			cfg, err := loadConfig(build, flags, config.Credentials)
			if err != nil {
				return err
			}
			req := usecase.RunRequest{Path: args[0], ReportDir: args[1], Drain: o.drain.channel()}
			if monitor != nil {
				req.Monitor = monitor
			}
			err = run(c.Context(), c.OutOrStdout(), build, cfg, req, o.drain, logsAboveTable(monitor)...)
			if closeErr := monitor.Close(); err == nil {
				err = closeErr
			}
			return config.NewSecretMask(cfg).MaskError(err)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindTarget(c.Flags(), build)
	c.Flags().StringVar(&progress, "progress", progressAuto, "show the scenarios' progress on the error output: auto, live, append or none")
	return c
}

// run's drain drains the run only while its use case runs: before, while the application
// starts and configures the plugins, and after, while it stops, it cancels the command.
func run(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, req usecase.RunRequest, drain *drainSignal, opts ...fx.Option) error {
	opts = append(opts, usecase.NewRunFxOptions(), discovery.NewFxOptions(), execution.NewFxOptions())
	return app.Execute(ctx, build, cfg, func(ctx context.Context, uc usecase.UseCase[usecase.RunRequest, *usecase.RunResult]) error {
		return drain.whileRunning(func() error { return runWith(ctx, out, uc, req) })
	}, opts...)
}

func runWith(ctx context.Context, out io.Writer, uc usecase.UseCase[usecase.RunRequest, *usecase.RunResult], req usecase.RunRequest) error {
	began := time.Now()
	result, err := uc.Execute(ctx, req)
	if result == nil {
		return err
	}
	table := tableOfResult(result)
	if err != nil && len(table.rows) == 0 {
		return err
	}
	printErr := printResult(out, table, req.ReportDir, time.Since(began))
	switch {
	case err != nil:
		return errors.Join(err, printErr)
	case printErr != nil:
		return printErr
	case !result.Passed():
		return errScenariosFailed
	}
	return nil
}

// printResult writes the final table, then the failures with their error blocks, then the totals
// and where the report is: complete without the progress on the error output. A table with no
// row is left out.
func printResult(out io.Writer, table *progressTable, reportDir string, took time.Duration) error {
	var b strings.Builder
	if len(table.rows) > 0 {
		f := newTableFormatter(table.rows)
		_, _ = b.WriteString(f.header() + "\n")
		for _, r := range table.rows {
			_, _ = b.WriteString(f.row(r, time.Time{}) + "\n")
		}
		if failures := table.failures(); len(failures) > 0 {
			_, _ = b.WriteString("\nFailures:\n")
			for _, r := range failures {
				_, _ = b.WriteString(f.entry(r, time.Time{}) + "\n")
			}
		}
		b.WriteString("\n")
	}
	_, _ = b.WriteString(table.totals(took) + "\n")
	if reportDir != "" {
		_, _ = b.WriteString("Report: " + reportDir + "\n")
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return fmt.Errorf("print result: %w", err)
	}
	return nil
}
