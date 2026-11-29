package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/usecase"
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
			if err := usecase.CheckVocabularyFormat(format); err != nil {
				return err
			}
			cfg, err := loadConfig(build, flags)
			if err != nil {
				return err
			}
			var path string
			if len(args) == 1 {
				path = args[0]
			}
			return exportVocabulary(c.Context(), c.OutOrStdout(), build, cfg, format, path)
		},
	}
	bindVocabularyFlags(c, &flags, &format, build)
	return c
}

func exportVocabulary(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, format, path string, opts ...fx.Option) error {
	return executeVocabulary(ctx, build, cfg, func(ctx context.Context, uc usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]) error {
		return exportVocabularyWith(ctx, out, uc, format, path)
	}, opts...)
}

// exportVocabularyWith writes to out when path is empty; the file is written only once the
// document is encoded, so a failure leaves no file behind.
func exportVocabularyWith(ctx context.Context, out io.Writer, uc usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult], format, path string) error {
	if path == "" {
		return vocabularyWith(ctx, out, uc, format)
	}
	b, err := encodeVocabulary(ctx, uc, format)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
