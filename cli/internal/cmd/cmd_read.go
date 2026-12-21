package cmd

import (
	"bytes"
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

// How many sentences each plugin declares, read from the vocabulary only for a table, the one form that shows them.
// The vocabulary launches every plugin: one that fails leaves the counts unknown, and the plugins are listed all the
// same.
func (r *reader) sentences(ctx context.Context) map[string]int {
	if r.format != components.FormatTable && r.format != components.FormatWide {
		return nil
	}
	counts, err := r.client.SentencesBySource(ctx)
	if err != nil {
		return nil
	}
	return counts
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

// Prints with print and, with watch, prints again each time what scope names changes (an execution, by id, or the
// list of executions when scope is empty), until ctx ends. On a terminal each print replaces the last; elsewhere a
// blank line comes between them.
func (r *reader) repeat(ctx context.Context, watch bool, scope string, print func(context.Context) error) error {
	if !watch {
		return print(ctx)
	}
	changes, err := r.client.Changes(ctx, scope)
	if err != nil {
		return err
	}
	out := r.out
	counted := &lineCounter{w: out}
	r.out = counted
	defer func() { r.out = out }()
	for first := true; ; first = false {
		if !first {
			if err := r.check(separate(out, counted.lines)); err != nil {
				return err
			}
			counted.lines = 0
		}
		if err := print(ctx); err != nil {
			return err
		}
		if closed, err := nextChange(ctx, "watch", changes, nil); err != nil {
			return err
		} else if closed {
			return asUnreachable(fmt.Errorf("%s stopped sending events", r.client.Server()))
		}
	}
}

// Waits for the next change, or for tick when it is not nil, then for the gap that gathers the changes that come at
// once. closed says the changes ended; it fails only when ctx ends, with what it was waiting for.
func nextChange(ctx context.Context, what string, changes <-chan struct{}, tick <-chan time.Time) (closed bool, err error) {
	select {
	case <-ctx.Done():
		return false, fmt.Errorf("%s: %w", what, ctx.Err())
	case _, ok := <-changes:
		closed = !ok
	case <-tick:
	}
	select {
	case <-ctx.Done():
		return closed, fmt.Errorf("%s: %w", what, ctx.Err())
	case <-time.After(followGap):
		return closed, nil
	}
}

// Before a watch prints again: on a terminal, the last print's lines are cleared; elsewhere, a blank line.
func separate(out io.Writer, lines int) error {
	var err error
	switch {
	case !isTerminal(out):
		_, err = io.WriteString(out, "\n")
	case lines > 0:
		_, err = fmt.Fprintf(out, "\x1b[%dA\x1b[J", lines)
	}
	if err != nil {
		return fmt.Errorf("print: %w", err)
	}
	return nil
}

// Counts the lines written through it.
type lineCounter struct {
	w     io.Writer
	lines int
}

func (c *lineCounter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.lines += bytes.Count(p[:n], []byte{'\n'})
	if err != nil {
		return n, fmt.Errorf("print: %w", err)
	}
	return n, nil
}
