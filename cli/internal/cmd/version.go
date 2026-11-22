package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// NewVersionCmd builds the `version` command.
func NewVersionCmd(build config.BuildInfo) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version and the commit the binary was built from",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return version(c.OutOrStdout(), build)
		},
	}
}

func version(out io.Writer, build config.BuildInfo) error {
	if _, err := fmt.Fprintf(out, "%s %s (%s)\n", build.Name, build.Version, build.Hash); err != nil {
		return fmt.Errorf("print version: %w", err)
	}
	return nil
}
