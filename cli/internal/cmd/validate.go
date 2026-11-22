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
	"github.com/delfimarime/sauron/cli/internal/service"
	"github.com/delfimarime/sauron/cli/internal/usecase"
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
		Use:   "validate <path>",
		Short: "Check a feature file (.feature) or the feature files of a book (a folder) without running them",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, err := loadConfig(c, build, flags)
			if err != nil {
				return err
			}
			return validate(c.Context(), c.OutOrStdout(), build, cfg, usecase.ValidateRequest{Path: args[0]})
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindEngine(c.Flags())
	return c
}

// validate executes the validate use case of the fx application, the base graph with the
// service layer, the use case and opts, through validateWith.
func validate(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, req usecase.ValidateRequest, opts ...fx.Option) error {
	opts = append(opts, service.NewFxOptions(), usecase.NewValidateFxOptions())
	return app.Execute(ctx, build, cfg, func(ctx context.Context, uc usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult]) error {
		return validateWith(ctx, out, uc, req)
	}, opts...)
}

// validateWith executes the injected validate use case and prints the report of every
// feature file.
func validateWith(ctx context.Context, out io.Writer, uc usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult], req usecase.ValidateRequest) error {
	result, err := uc.Execute(ctx, req)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, f := range result.Features {
		if f.Err != nil {
			fmt.Fprintf(&b, "invalid  %s: %s\n", f.Source.Path, strings.ReplaceAll(f.Err.Error(), "\n", "\n         "))
			continue
		}
		fmt.Fprintf(&b, "ok       %s (%d scenarios)\n", f.Source.Path, f.Scenarios)
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return fmt.Errorf("print report: %w", err)
	}
	if !result.Valid() {
		return errInvalidFeatures
	}
	return nil
}
