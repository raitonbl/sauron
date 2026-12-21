package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func newStatusCmd(build config.BuildInfo) *cobra.Command {
	var flags readFlags
	formats := []components.Format{components.FormatTable}
	c := &cobra.Command{
		Use:   "status",
		Short: "Print whether the Sauron server answers, how long it has been up, what it is set up with and what runs",
		Long: "Print the Sauron server this command reaches and how long it has been up, the repository and engine it was started " +
			"with, how many projects its home holds, and the executions and scenarios running now.\n\n" +
			"A server that does not answer fails the command with status 69, as every read does.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return flags.run(c, build, formats, func(ctx context.Context, r *reader) error {
				return status(ctx, r)
			})
		},
	}
	flags.bind(c, build, formats...)
	return c
}

func status(ctx context.Context, r *reader) error {
	info, err := r.client.Info(ctx)
	if err != nil {
		return err
	}
	projects, err := r.client.Projects(ctx)
	if err != nil {
		return err
	}
	executions, err := r.client.Executions(ctx, "")
	if err != nil {
		return err
	}
	return r.check(components.WriteFields(r.out, statusFields(r.client.Server(), info, len(projects), executions, r.now)))
}

func statusFields(server string, info client.Info, projects int, executions []client.Item[client.Execution], now time.Time) []components.Field {
	up := server
	if !info.StartDate.IsZero() {
		up += ", up " + uptime(now.Sub(info.StartDate))
	}
	engine := info.Engine.Name
	if info.Engine.Kind != "" {
		engine += " (" + info.Engine.Kind + ")"
	}
	running, scenarios := 0, 0
	for _, item := range executions {
		if model.ExecutionState(item.Value.State).Finished() {
			continue
		}
		running++
		scenarios += item.Value.ScenarioCount["RUNNING"]
	}
	return []components.Field{
		{Label: "Server", Value: up},
		{Label: "Repository", Value: info.Repository.Kind},
		{Label: "Engine", Value: engine},
		{Label: "Projects", Value: fmt.Sprint(projects)},
		{Label: "Running", Value: plural(running, "execution") + ", " + plural(scenarios, "scenario")},
	}
}

// How long the server has been up: days and hours past a day, else as a run's duration is shown.
func uptime(d time.Duration) string {
	d = max(d, 0)
	if d < 24*time.Hour {
		return components.Duration(d)
	}
	return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
}
