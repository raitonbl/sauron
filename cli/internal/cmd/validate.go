package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app"
	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine"
	"github.com/delfimarime/hecate/cli/internal/usecase"
	validatecase "github.com/delfimarime/hecate/cli/internal/usecase/validate"
)

var (
	// errInvalidFeatures makes the command exit non-zero once the report is printed.
	errInvalidFeatures = errors.New("one or more feature files are invalid")
)

// NewValidateCmd builds the `validate` command. It reads the CLI configuration too: the
// vocabulary will include the sentences of the extensions it enables, and --engine
// selects the engine whose sentences the feature files are checked against.
func NewValidateCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags configFlags
	)
	c := &cobra.Command{
		Use:   "validate <path>...",
		Short: "Check feature files (.feature, .gherkin) or books (folders of feature files) without running them",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := loadConfig(c, build, flags)
			if err != nil {
				return err
			}
			return validate(c.Context(), c.OutOrStdout(), build, cfg, validatecase.Request{Paths: args})
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindEngine(c.Flags())
	return c
}

// validate executes the validate use case of the fx application, the base graph with the
// engine, the use case and opts, through validateWith.
func validate(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, req validatecase.Request, opts ...fx.Option) error {
	opts = append(opts, engine.NewFxOptions(), validatecase.NewFxOptions())
	return app.Execute(ctx, build, cfg, func(ctx context.Context, uc usecase.UseCase[validatecase.Request, *validatecase.Result]) error {
		return validateWith(ctx, out, uc, req)
	}, opts...)
}

// validateWith executes the injected validate use case and prints the report of every
// unit.
func validateWith(ctx context.Context, out io.Writer, uc usecase.UseCase[validatecase.Request, *validatecase.Result], req validatecase.Request) error {
	result, err := uc.Execute(ctx, req)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, u := range result.Units {
		verdict := "invalid"
		if u.Valid() {
			verdict = "valid"
		}
		fmt.Fprintf(&b, "%s: %s\n", unitLabel(u.Unit), verdict)
		for _, f := range u.Features {
			if f.Err != nil {
				fmt.Fprintf(&b, "  invalid  %s: %s\n", f.Source.Path, strings.ReplaceAll(f.Err.Error(), "\n", "\n           "))
				continue
			}
			fmt.Fprintf(&b, "  ok       %s (%d scenarios)\n", f.Source.Path, f.Scenarios)
		}
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return fmt.Errorf("print report: %w", err)
	}
	if !result.Valid() {
		return errInvalidFeatures
	}
	return nil
}
