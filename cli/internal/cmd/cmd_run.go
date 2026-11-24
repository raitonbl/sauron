package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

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
)

func NewRunCmd(build config.BuildInfo, opts ...Option) *cobra.Command {
	var (
		outputDir string
		flags     configFlags
	)
	o := newOptions(opts)
	c := &cobra.Command{
		Use:   "run <path>",
		Short: "Run the scenarios of a feature file (.feature) or of the feature files of a book (a folder)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := loadConfig(build, flags, config.Credentials)
			if err != nil {
				return err
			}
			req := usecase.RunRequest{Path: args[0], LogDir: outputDir, Drain: o.drain.channel()}
			return run(c.Context(), c.OutOrStdout(), build, cfg, req, o.drain)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindTarget(c.Flags(), build)
	c.Flags().StringVar(&outputDir, "output-dir", "", "write each scenario's execution log to <dir>/[<book>/]<feature>/<scenario>.log")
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
	result, err := uc.Execute(ctx, req)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, f := range result.Features {
		verdict := "failed"
		if f.Passed() {
			verdict = "passed"
		}
		fmt.Fprintf(&b, "feature %s: %s\n", f.Source.Path, verdict)
		for _, s := range f.Scenarios {
			fmt.Fprintf(&b, "  %-8s %s:%d %s", s.Outcome, s.Scenario.Source.Path, s.Scenario.Line(), s.Scenario.Name)
			if s.Err != nil {
				fmt.Fprintf(&b, ": %v", s.Err)
			}
			b.WriteByte('\n')
		}
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return fmt.Errorf("print result: %w", err)
	}
	if !result.Passed() {
		return errScenariosFailed
	}
	return nil
}
