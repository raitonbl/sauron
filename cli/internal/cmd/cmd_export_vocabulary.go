package cmd

import (
	"context"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func newExportVocabularyCmd(build config.BuildInfo) *cobra.Command {
	var (
		format string
		flags  configFlags
	)
	c := &cobra.Command{
		Use:   "vocabulary [path]",
		Short: "Write the sentences, placeholder types and dynamic values scenarios may use, as JSON or YAML",
		Long: `Write what scenarios can be written with the configured repository, engine and extensions
to path, or to the standard output when no path is given. A missing folder is not created.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := appusecase.CheckDocumentFormat(format); err != nil {
				return err
			}
			cfg, err := flags.load(build)
			if err != nil {
				return err
			}
			return exportVocabulary(c.Context(), c.OutOrStdout(), build, cfg, format, exportPath(args))
		},
	}
	bindVocabularyFlags(c, &flags, &format, build)
	return c
}

func exportVocabulary(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, format, path string, opts ...fx.Option) error {
	return executeVocabulary(ctx, build, cfg, func(ctx context.Context, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) error {
		return exportVocabularyWith(ctx, out, uc, format, path)
	}, opts...)
}

// The file is written only once the document is encoded, so a failed encode leaves no file behind.
func exportVocabularyWith(ctx context.Context, out io.Writer, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult], format, path string) error {
	b, err := encodeVocabulary(ctx, uc, format)
	if err != nil {
		return err
	}
	return writeExport(out, "vocabulary", b, path)
}
