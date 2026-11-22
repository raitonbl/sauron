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
	"github.com/delfimarime/sauron/cli/internal/engine"
	"github.com/delfimarime/sauron/cli/internal/usecase"
	runcase "github.com/delfimarime/sauron/cli/internal/usecase/run"
)

var (
	// errScenariosFailed makes the command exit non-zero once the results are printed.
	errScenariosFailed = errors.New("one or more units did not pass")
)

// NewRunCmd builds the `run` command.
func NewRunCmd(build config.BuildInfo) *cobra.Command {
	var (
		outputDir string
		flags     configFlags
	)
	c := &cobra.Command{
		Use:   "run <path>...",
		Short: "Run the scenarios of feature files (.feature, .gherkin) or books (folders of feature files)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := loadConfig(c, build, flags, config.Credentials)
			if err != nil {
				return err
			}
			return run(c.Context(), c.OutOrStdout(), build, cfg, runcase.Request{Paths: args, LogDir: outputDir})
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindTarget(c.Flags(), build)
	c.Flags().StringVar(&outputDir, "output-dir", "", "write each scenario's execution log to <dir>/[<book>/]<feature>/<scenario>.log")
	return c
}

// run executes the run use case of the fx application, the base graph with the
// engine, the use case and opts, through runWith.
func run(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, req runcase.Request, opts ...fx.Option) error {
	opts = append(opts, engine.NewFxOptions(), runcase.NewFxOptions())
	return app.Execute(ctx, build, cfg, func(ctx context.Context, uc usecase.UseCase[runcase.Request, *runcase.Result]) error {
		return runWith(ctx, out, uc, req)
	}, opts...)
}

// runWith executes the injected run use case and prints the result of every unit.
func runWith(ctx context.Context, out io.Writer, uc usecase.UseCase[runcase.Request, *runcase.Result], req runcase.Request) error {
	result, err := uc.Execute(ctx, req)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, u := range result.Units {
		verdict := "failed"
		if u.Passed() {
			verdict = "passed"
		}
		fmt.Fprintf(&b, "%s: %s\n", unitLabel(u.Unit), verdict)
		for _, s := range u.Scenarios {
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
