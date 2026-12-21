package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

func newVersionCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags  configFlags
		server serverFlags
	)
	c := &cobra.Command{
		Use:   "version",
		Short: "Print the version of this command and of the Sauron server it reaches",
		Long:  "Print the version of this command and of the Sauron server it reaches.\n\nA server that does not answer is shown as <none>; it does not fail the command.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := printVersion(c.OutOrStdout(), "Client:", versionOf(build.Version, build.Hash), ""); err != nil {
				return err
			}
			cfg, err := flags.load(build)
			if err != nil {
				return printVersion(c.OutOrStdout(), "Server:", "<none>", err.Error())
			}
			if err := server.check(cfg); err != nil {
				return err
			}
			return serverVersion(c.Context(), c.OutOrStdout(), build, cfg, server)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindHome(c.Flags(), build)
	server.bind(c.Flags())
	return c
}

type versionDeps struct {
	fx.In
	Client *http.Client
}

func serverVersion(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, server serverFlags, opts ...fx.Option) error {
	return asErrored(execute(ctx, build, cfg, func(ctx context.Context, deps versionDeps) error {
		c, err := server.client(deps.Client, cfg)
		if err != nil {
			return err
		}
		return versionWith(ctx, out, c)
	}, fx.Options(newFxOption(), fx.Options(opts...))))
}

// A server that does not answer is a line of the output, not an error.
func versionWith(ctx context.Context, out io.Writer, c *client.Client) error {
	info, err := c.Info(ctx)
	if err != nil {
		return printVersion(out, "Server:", "<none>", "cannot reach "+c.Server())
	}
	return printVersion(out, "Server:", versionOf(info.Version, info.Hash), c.Server())
}

func printVersion(out io.Writer, label, version, detail string) error {
	line := fmt.Sprintf("%-8s %s", label, version)
	if detail != "" {
		line += "  " + detail
	}
	if _, err := io.WriteString(out, line+"\n"); err != nil {
		return asErrored(fmt.Errorf("print version: %w", err))
	}
	return nil
}

func versionOf(version, hash string) string {
	if hash == "" {
		return version
	}
	return version + " (" + hash + ")"
}
