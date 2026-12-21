package cmd

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// The flags of a command that reads from a running Sauron: the configuration, to find its port, --server and the
// output flags.
type readFlags struct {
	config configFlags
	server serverFlags
	output outputFlags
}

func (f *readFlags) bind(c *cobra.Command, build config.BuildInfo, formats ...components.Format) {
	f.config.bindSource(c.Flags(), build)
	f.config.bindHome(c.Flags(), build)
	f.server.bind(c.Flags())
	f.output.bind(c.Flags(), formats...)
}

// What a read prints with, and the server it asks.
type reader struct {
	client  *client.Client
	out     io.Writer
	errOut  io.Writer
	format  components.Format
	style   components.Style
	verbose bool
	now     time.Time
}

// Refuses a bad -o or --server before anything runs, loads the configuration, then calls fn with the server's client
// on the graph's one HTTP client.
func (f *readFlags) run(c *cobra.Command, build config.BuildInfo, formats []components.Format, fn func(context.Context, *reader) error, opts ...fx.Option) error {
	return runRead(f, c, build, formats, func(d versionDeps) *http.Client { return d.Client }, func(ctx context.Context, r *reader, _ versionDeps) error {
		return fn(ctx, r)
	}, opts...)
}

// run, for a read that needs more of the graph than its HTTP client: D is the fx.In struct it takes.
func runRead[D any](f *readFlags, c *cobra.Command, build config.BuildInfo, formats []components.Format, httpClient func(D) *http.Client, fn func(context.Context, *reader, D) error, opts ...fx.Option) error {
	format, err := f.output.format(formats...)
	if err != nil {
		return err
	}
	cfg, err := f.config.load(build)
	if err != nil {
		return err
	}
	if err := f.server.check(cfg); err != nil {
		return err
	}
	out := f.output.writer(c.OutOrStdout())
	return asErrored(execute(c.Context(), build, cfg, func(ctx context.Context, deps D) error {
		cl, err := f.server.client(httpClient(deps), cfg)
		if err != nil {
			return err
		}
		r := &reader{client: cl, out: out, errOut: c.ErrOrStderr(), format: format, style: components.NewStyle(out, f.output.noColor), verbose: f.output.verbose, now: time.Now()}
		if r.verbose {
			if _, err := fmt.Fprintf(r.errOut, "Server: %s\n", cl.Server()); err != nil {
				return fmt.Errorf("print: %w", err)
			}
		}
		return fn(ctx, r, deps)
	}, fx.Options(newFxOption(), fx.Options(opts...))))
}

// Prints a list: its table, one kind/name per line, or the API's representation of every item.
func (r *reader) list(kind string, table components.Table, names []string, raws []jsontext.Value) error {
	switch r.format {
	case components.FormatName:
		return r.check(components.WriteNames(r.out, kind, names))
	case components.FormatJSON, components.FormatYAML:
		return r.check(components.WriteList(r.out, r.format, raws))
	default:
		return r.check(table.Write(r.out, r.format == components.FormatWide))
	}
}

// Marks a failure to print as Sauron's own error.
func (r *reader) check(err error) error {
	if err != nil {
		return asErrored(err)
	}
	return nil
}

// A state as its symbol and word, coloured on a terminal.
func (r *reader) status(state string) string {
	return r.style.Status(state)
}
