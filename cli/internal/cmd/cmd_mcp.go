package cmd

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/console/server/mcp"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Bounds the check for a Sauron server on the port.
const sauronProbeTimeout = 2 * time.Second

func newMCPCmd(build config.BuildInfo, o options) *cobra.Command {
	var flags configFlags
	c := &cobra.Command{
		Use:   "mcp",
		Short: "Serve Sauron's tools to an AI agent over MCP on stdin and stdout",
		Long: "Serve Sauron's tools to an AI agent over MCP on stdin and stdout.\n\nRefuses to start while a Sauron server answers on the port, " +
			"whose address the agent connects to instead. Ends when the agent closes stdin; the executions it started end with it and are not kept.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			flags.hasPort = c.Flags().Changed("port")
			cfg, err := serverConfig(build, flags)
			if err != nil {
				return err
			}
			return serveMCP(c.Context(), c.InOrStdin(), c.OutOrStdout(), build, cfg, o.drain)
		},
	}
	flags.bindPort(c.Flags())
	flags.bindSource(c.Flags(), build)
	flags.bindRepository(c.Flags(), build)
	flags.bindEngine(c.Flags())
	return c
}

type mcpDeps struct {
	fx.In
	MCP        *mcp.Server
	Executions service.ExecutionService
	Client     *http.Client
}

// Nothing but the protocol may reach out: the logs and traces go to the error output.
func serveMCP(ctx context.Context, in io.Reader, out io.Writer, build config.BuildInfo, cfg config.Configuration, d *drain, opts ...fx.Option) error {
	return asFailure(execute(ctx, build, cfg, func(ctx context.Context, deps mcpDeps) error {
		return serveMCPWith(ctx, cfg.Web.Port, deps.Client, deps.Executions, func(ctx context.Context) error {
			return deps.MCP.ServeStdio(ctx, in, out)
		})
	}, fx.Options(newFxOption(asStdioServer(), withStepGroups(d.stepGroups())), fx.Options(opts...))))
}

// Refuses while a Sauron server answers on port; else serves, then stops the executions, as the server does.
func serveMCPWith(ctx context.Context, port int, client *http.Client, executions service.ExecutionService, serve func(context.Context) error) error {
	if sauronAnswers(ctx, client, port) {
		return fmt.Errorf("a Sauron server is running; connect your agent to http://127.0.0.1:%d/mcp", port)
	}
	err := serve(ctx)
	stopErr := executions.Stop(ctx)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if stopErr != nil {
		return fmt.Errorf("shut down: %w", stopErr)
	}
	return nil
}

// A JSON 200 from the info route is a Sauron server; anything else, a refusal or a timeout included, is not.
func sauronAnswers(ctx context.Context, client *http.Client, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, sauronProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(port)+"/api/v1/info", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return resp.StatusCode == http.StatusOK && err == nil && mediaType == "application/json"
}
