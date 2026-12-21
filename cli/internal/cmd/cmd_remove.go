package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// The states of an execution that has not ended.
var unfinished = []string{"STARTING", "RUNNING", "CANCELLING"}

func newRemoveCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "remove",
		Short: "Take a project or an execution out of a running Sauron",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(newRemoveProjectCmd(build), newRemoveExecutionCmd(build))
	return c
}

func newRemoveProjectCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags readFlags
		yes   bool
	)
	c := &cobra.Command{
		Use:     "project <name>",
		Aliases: []string{"proj"},
		Short:   "Remove a project and its executions from Sauron's home; refused while one of them runs",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := canAsk(c, yes); err != nil {
				return err
			}
			return flags.run(c, build, []components.Format{components.FormatTable}, func(ctx context.Context, r *reader) error {
				return removeProject(ctx, c, r, args[0], yes)
			})
		},
	}
	flags.bind(c, build)
	bindYes(c, &yes)
	return c
}

func removeProject(ctx context.Context, c *cobra.Command, r *reader, name string, yes bool) error {
	p, err := r.client.Project(ctx, name)
	if err != nil {
		return err
	}
	executions, err := r.client.Executions(ctx, name)
	if err != nil {
		return err
	}
	var running []string
	for _, e := range executions {
		if isUnfinished(e.Value.State) {
			running = append(running, e.Value.Name)
		}
	}
	if len(running) > 0 {
		return asFailure(fmt.Errorf("%s has %d running execution(s) (%s).\nStop it first: sauron stop execution %s -p %s", name, len(running), strings.Join(running, ", "), running[0], name))
	}
	warning := fmt.Sprintf("This removes %s and its %d executions from Sauron. The files in Git are not touched.", name, len(executions))
	if p.Value.Kind != "git" {
		warning = fmt.Sprintf("This removes %s and its %d executions from Sauron, and deletes its folder %s.", name, len(executions), p.Value.Path)
	}
	if err := confirm(c, yes, warning, "project", name); err != nil {
		return err
	}
	if err := r.client.RemoveProject(ctx, name); err != nil {
		return err
	}
	return printDone(r, "project", name, "removed")
}

func newRemoveExecutionCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags   readFlags
		project string
		yes     bool
	)
	c := &cobra.Command{
		Use:     "execution <name>",
		Aliases: []string{"ex"},
		Short:   "Remove a finished execution, its record and its report",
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
				return removeExecution(ctx, c, r, e.Value, yes)
			})
		},
	}
	flags.bind(c, build)
	bindProject(c, &project)
	bindYes(c, &yes)
	return c
}

func removeExecution(ctx context.Context, c *cobra.Command, r *reader, e client.Execution, yes bool) error {
	if isUnfinished(e.State) {
		return asFailure(fmt.Errorf("execution %s is %s.\nStop it first: sauron stop execution %s -p %s", e.Name, components.StatusWord(e.State), e.Name, e.Project))
	}
	warning := fmt.Sprintf("This removes execution %s of %s, its record and its report.", e.Name, e.Project)
	if err := confirm(c, yes, warning, "execution", e.Name); err != nil {
		return err
	}
	if err := r.client.RemoveExecution(ctx, e.ID); err != nil {
		return err
	}
	return printDone(r, "execution", e.Name, "removed")
}

func isUnfinished(state string) bool {
	for _, s := range unfinished {
		if s == state {
			return true
		}
	}
	return false
}
