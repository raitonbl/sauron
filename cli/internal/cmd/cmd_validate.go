package cmd

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

var (
	errInvalidFeatures = errors.New("one or more feature files are invalid")
)

func newValidateCmd(build config.BuildInfo, o options) *cobra.Command {
	var (
		flags configFlags
	)
	c := &cobra.Command{
		Use:   "validate <path>",
		Short: "Check a feature file (.feature) or the feature files of a project (a folder) without running them",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) (err error) {
			cfg, err := flags.load(build, config.EngineSelected, runtime.CommitMessageRenders)
			if err != nil {
				return err
			}
			src, err := runSource{kind: sourceLocal}.open(c.Context(), cfg, args[0], o.openLocal, nil)
			if err != nil {
				return asFailure(maskBeforeGraph(cfg, err))
			}
			defer func() { err = errors.Join(err, maskBeforeGraph(cfg, src.Close())) }()
			cfg.Types = src.MergedTypes(cfg.Types)
			return validate(c.Context(), c.OutOrStdout(), build, cfg, executionusecase.ValidateRequest{Source: src, Scenario: runSource{kind: sourceLocal}.selection(args[0])})
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindEngine(c.Flags())
	return c
}

func validate(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, req executionusecase.ValidateRequest, opts ...fx.Option) error {
	return asFailure(execute(ctx, build, cfg, func(ctx context.Context, uc appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]) error {
		return validateWith(ctx, out, uc, req)
	}, fx.Options(newFxOption(), fx.Options(opts...))))
}

func validateWith(ctx context.Context, out io.Writer, uc appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult], req executionusecase.ValidateRequest) error {
	result, err := uc.Execute(ctx, req)
	if err != nil {
		return err
	}
	if err := components.WriteValidation(out, result); err != nil {
		return err
	}
	if !result.Valid() {
		return errInvalidFeatures
	}
	return nil
}
