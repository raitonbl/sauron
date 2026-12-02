package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func newShowVocabularyCmd(build config.BuildInfo) *cobra.Command {
	var (
		format string
		flags  configFlags
	)
	c := &cobra.Command{
		Use:   "vocabulary",
		Short: "Print the sentences, placeholder types and dynamic values scenarios may use, as JSON or YAML",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := appusecase.CheckDocumentFormat(format); err != nil {
				return err
			}
			cfg, err := flags.load(build)
			if err != nil {
				return err
			}
			return showVocabulary(c.Context(), c.OutOrStdout(), build, cfg, format)
		},
	}
	bindVocabularyFlags(c, &flags, &format, build)
	return c
}

func bindVocabularyFlags(c *cobra.Command, flags *configFlags, format *string, build config.BuildInfo) {
	flags.bindSource(c.Flags(), build)
	flags.bindRepositoryKind(c.Flags())
	flags.bindEngine(c.Flags())
	bindFormat(c.Flags(), format)
}

func showVocabulary(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, format string, opts ...fx.Option) error {
	return executeVocabulary(ctx, build, cfg, func(ctx context.Context, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) error {
		return showVocabularyWith(ctx, out, uc, format)
	}, opts...)
}

func executeVocabulary(ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) error, opts ...fx.Option) error {
	return asFailure(execute(ctx, build, cfg, fn, fx.Options(newFxOption(withPlugins(plugin.WithoutSettings())), fx.Options(opts...))))
}

// Encodes the whole document before writing it, so a failed encode writes nothing.
func showVocabularyWith(ctx context.Context, out io.Writer, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult], format string) error {
	b, err := encodeVocabulary(ctx, uc, format)
	if err != nil {
		return err
	}
	if _, err := out.Write(b); err != nil {
		return fmt.Errorf("print vocabulary: %w", err)
	}
	return nil
}

func encodeVocabulary(ctx context.Context, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult], format string) ([]byte, error) {
	doc, err := uc.Execute(ctx, executionusecase.GetVocabularyRequest{})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := doc.Encode(&b, format); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
