// Package cmd is the command line: cobra commands that parse flags and render results; no behaviour lives here.
package cmd

import (
	"github.com/spf13/cobra"

	"github.com/delfimarime/sauron/cli/internal/app"
	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func New(appName, appVersion, appHash string) *cobra.Command {
	build := config.BuildInfo{Name: appName, Version: appVersion, Hash: appHash}
	c := &cobra.Command{
		Use:          appName,
		Short:        "Test CI/CD workflows with scenarios written in a closed Gherkin vocabulary",
		SilenceUsage: true,
		PersistentPreRun: func(c *cobra.Command, _ []string) {
			c.SetContext(app.WithCommand(c.Context(), c.CommandPath()))
		},
	}
	c.AddCommand(
		NewRunCmd(build), NewValidateCmd(build), NewVocabularyCmd(build), NewVersionCmd(build),
	)
	return c
}
