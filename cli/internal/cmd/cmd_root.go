// Package cmd is the command line: cobra commands that parse flags and render results; no behaviour lives here.
package cmd

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func New(appName, appVersion, appHash string, opts ...Option) *cobra.Command {
	build := config.BuildInfo{Name: appName, Version: appVersion, Hash: appHash}
	o := newOptions(opts)
	c := &cobra.Command{
		Use:          appName,
		Short:        "Test CI/CD workflows with scenarios written in a closed Gherkin vocabulary",
		Long:         "Test CI/CD workflows with scenarios written in a closed Gherkin vocabulary.\n\nsauron serve starts the web app; the other commands run scenarios here or ask the Sauron it serves.",
		SilenceUsage: true,
		PersistentPreRun: func(c *cobra.Command, _ []string) {
			c.SetContext(withCommand(c.Context(), c.CommandPath()))
		},
	}
	c.SetFlagErrorFunc(refuseFlag)
	c.AddCommand(
		newServeCmd(build, o), newRunCmd(build, o), newRetryCmd(build, o), newLogsCmd(build), newCheckCmd(build, o), newMCPCmd(build, o),
		newGetCmd(build), newDescribeCmd(build), newAddCmd(build), newRemoveCmd(build), newStopCmd(build), newConfigCmd(build), newExportCmd(build), newVersionCmd(build), newStatusCmd(build),
	)
	for _, group := range c.Commands() {
		refuseUnknownSubcommands(group)
	}
	return c
}

// A group, such as get, prints its help when given no command, and refuses one it does not have as a usage error:
// cobra would print the help and succeed, so a removed command, such as export vocabulary, would seem to work.
func refuseUnknownSubcommands(group *cobra.Command) {
	if group.Runnable() || !group.HasSubCommands() {
		return
	}
	group.Args = cobra.ArbitraryArgs
	group.RunE = func(c *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unknown command %q for %q", args[0], c.CommandPath())
		}
		if err := c.Help(); err != nil {
			return fmt.Errorf("print help: %w", err)
		}
		return nil
	}
}

var unknownFlag = regexp.MustCompile(`^unknown (?:flag: --([^ =]+)|shorthand flag: '(.)' in )`)

// A flag the command does not take is refused, and the error names the commands that take it, so the user learns
// where it belongs; every other flag error is as cobra made it.
func refuseFlag(c *cobra.Command, err error) error {
	m := unknownFlag.FindStringSubmatch(err.Error())
	if m == nil {
		return err
	}
	takers := commandsTaking(c.Root(), func(flags *pflag.FlagSet) bool {
		if m[1] != "" {
			return flags.Lookup(m[1]) != nil
		}
		return flags.ShorthandLookup(m[2]) != nil
	})
	if len(takers) == 0 {
		return err
	}
	return fmt.Errorf("%w: %s does not take it; %s does", err, c.CommandPath(), strings.Join(takers, ", "))
}

// The paths of the runnable commands whose own flags have one that takes holds, sorted.
func commandsTaking(root *cobra.Command, takes func(*pflag.FlagSet) bool) []string {
	var out []string
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Runnable() && takes(c.LocalNonPersistentFlags()) {
			out = append(out, c.CommandPath())
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	slices.Sort(out)
	return out
}
