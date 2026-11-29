package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/usecase"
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
			if err := usecase.CheckVocabularyFormat(format); err != nil {
				return err
			}
			cfg, err := loadConfig(build, flags)
			if err != nil {
				return err
			}
			return vocabulary(c.Context(), c.OutOrStdout(), build, cfg, format)
		},
	}
	bindVocabularyFlags(c, &flags, &format, build)
	return c
}

func bindVocabularyFlags(c *cobra.Command, flags *configFlags, format *string, build config.BuildInfo) {
	flags.bindSource(c.Flags(), build)
	flags.bindRepositoryKind(c.Flags())
	flags.bindEngine(c.Flags())
	bindVocabularyFormat(c.Flags(), format)
}

// vocabulary takes no engine: no scenario runs.
func vocabulary(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, format string, opts ...fx.Option) error {
	return executeVocabulary(ctx, build, cfg, func(ctx context.Context, uc usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]) error {
		return vocabularyWith(ctx, out, uc, format)
	}, opts...)
}

func executeVocabulary(ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]) error, opts ...fx.Option) error {
	opts = append(opts, usecase.NewGetVocabularyFxOptions())
	return app.Execute(ctx, build, cfg, fn, opts...)
}

// vocabularyWith encodes the whole document before writing it, so a failed encode writes nothing.
func vocabularyWith(ctx context.Context, out io.Writer, uc usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult], format string) error {
	b, err := encodeVocabulary(ctx, uc, format)
	if err != nil {
		return err
	}
	if _, err := out.Write(b); err != nil {
		return fmt.Errorf("print vocabulary: %w", err)
	}
	return nil
}

func encodeVocabulary(ctx context.Context, uc usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult], format string) ([]byte, error) {
	if err := usecase.CheckVocabularyFormat(format); err != nil {
		return nil, err
	}
	doc, err := uc.Execute(ctx, usecase.GetVocabularyRequest{})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := doc.Encode(&b, format); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
