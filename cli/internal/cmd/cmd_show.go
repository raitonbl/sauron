package cmd

import (
	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func newShowCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "show",
		Short: "Print a document to the standard output",
	}
	c.AddCommand(newShowVocabularyCmd(build))
	return c
}
