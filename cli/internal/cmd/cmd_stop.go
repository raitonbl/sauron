package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

func newStopCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "stop",
		Short: "Stop an execution of a running Sauron",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(newStopExecutionCmd(build))
	return c
}

func newStopExecutionCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags   readFlags
		project string
		yes     bool
	)
	c := &cobra.Command{
		Use:     "execution <name>",
		Aliases: []string{"ex"},
		Short:   "Stop an execution, as the web app's Stop does: its running steps fail and clean up",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := canAsk(c, yes); err != nil {
				return err
			}
			return flags.run(c, build, []components.Format{components.FormatTable}, func(ctx context.Context, r *reader) error {
				e, err := r.execution(ctx, project, args[0])
				if err != nil {
					return err
				}
				return stopExecution(ctx, c, r, e.Value, yes)
			})
		},
	}
	flags.bind(c, build)
	bindProject(c, &project)
	bindYes(c, &yes)
	return c
}

func stopExecution(ctx context.Context, c *cobra.Command, r *reader, e client.Execution, yes bool) error {
	if !isUnfinished(e.State) {
		return asFailure(fmt.Errorf("execution %s already ended: %s", e.Name, components.StatusWord(e.State)))
	}
	warning := fmt.Sprintf("This stops execution %s of %s: its running steps fail and clean up, and the scenarios not started never run.", e.Name, e.Project)
	if err := confirm(c, yes, warning, "execution", e.Name); err != nil {
		return err
	}
	if _, err := r.client.StopExecution(ctx, e.ID); err != nil {
		return err
	}
	return printDone(r, "execution", e.Name, "stopping")
}
