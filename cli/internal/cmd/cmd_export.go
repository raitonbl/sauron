package cmd

import (
	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func NewExportCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "export",
		Short: "Write a document to a file, or to the standard output without one",
	}
	c.AddCommand(NewExportVocabularyCmd(build))
	return c
}
