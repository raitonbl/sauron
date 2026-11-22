package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"go.uber.org/fx"
	"go.yaml.in/yaml/v3"

	"github.com/delfimarime/sauron/cli/internal/app"
	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/cmd/web"
	"github.com/delfimarime/sauron/cli/internal/usecase"
	vocabularycase "github.com/delfimarime/sauron/cli/internal/usecase/vocabulary"
)

// The formats of the vocabulary.
const (
	formatHTML = "html"
	formatJSON = "json"
	formatYAML = "yaml"
)

const (
	// shutdownTimeout bounds how long the server waits for a request in flight once the
	// command is cancelled.
	shutdownTimeout = 5 * time.Second
)

func NewVocabularyCmd(build config.BuildInfo) *cobra.Command {
	var (
		o     vocabularyOutput
		flags configFlags
	)
	c := &cobra.Command{
		Use:     "vocabulary [file]",
		Aliases: []string{"vocab"},
		Short:   "Show the sentences, placeholder types and dynamic values scenarios may use, as a page (html), JSON or YAML",
		Long: `Show what scenarios can be written with the configured repository, engine and extensions.

json and yaml go to the standard output, or to file when given. html with a file
writes one self-contained page; without one it serves the page on --addr until the
command is interrupted.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 1 {
				o.file = args[0]
			}
			if err := o.check(); err != nil {
				return err
			}
			cfg, err := loadConfig(c, build, flags)
			if err != nil {
				return err
			}
			return vocabulary(c.Context(), c.OutOrStdout(), build, cfg, o)
		},
	}
	flags.bindSource(c.Flags(), build)
	flags.bindRepositoryKind(c.Flags())
	flags.bindEngine(c.Flags())
	c.Flags().StringVar(&o.format, "format", formatHTML, "format of the vocabulary: html, json or yaml")
	c.Flags().StringVar(&o.addr, "addr", "127.0.0.1:0", "address the html page is served on when no file is given")
	return c
}

// vocabulary executes the vocabulary use case of the fx application, the base graph
// with the use case and opts, through vocabularyWith. The engine is not part of it:
// no scenario runs.
func vocabulary(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, o vocabularyOutput, opts ...fx.Option) error {
	opts = append(opts, vocabularycase.NewFxOptions())
	return app.Execute(ctx, build, cfg, func(ctx context.Context, in struct {
		fx.In
		UseCase usecase.UseCase[vocabularycase.Request, *vocabularycase.Result]
		Fs      afero.Fs
	}) error {
		return vocabularyWith(ctx, out, in.UseCase, in.Fs, o)
	}, opts...)
}

// vocabularyWith executes the injected vocabulary use case and delivers the document:
// to the file, to out, or, for an html page with no file, on the address until ctx is
// done.
func vocabularyWith(ctx context.Context, out io.Writer, uc usecase.UseCase[vocabularycase.Request, *vocabularycase.Result], fs afero.Fs, o vocabularyOutput) error {
	if err := o.check(); err != nil {
		return err
	}
	doc, err := uc.Execute(ctx, vocabularycase.Request{})
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := encode(&b, o.format, doc); err != nil {
		return err
	}
	switch {
	case o.file != "":
		if err := afero.WriteFile(fs, o.file, b.Bytes(), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", o.file, err)
		}
	case o.format == formatHTML:
		return serve(ctx, out, o.addr, b.Bytes())
	default:
		if _, err := out.Write(b.Bytes()); err != nil {
			return fmt.Errorf("print vocabulary: %w", err)
		}
	}
	return nil
}

// encode writes doc to w in format.
func encode(w io.Writer, format string, doc *vocabularycase.Result) error {
	switch format {
	case formatJSON:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(doc); err != nil {
			return fmt.Errorf("encode vocabulary: %w", err)
		}
	case formatYAML:
		enc := yaml.NewEncoder(w)
		enc.SetIndent(2)
		if err := enc.Encode(doc); err != nil {
			return fmt.Errorf("encode vocabulary: %w", err)
		}
		if err := enc.Close(); err != nil {
			return fmt.Errorf("encode vocabulary: %w", err)
		}
	default:
		if err := web.Render(w, doc); err != nil {
			return fmt.Errorf("render vocabulary: %w", err)
		}
	}
	return nil
}

// serve answers the page on addr, prints its URL to out and returns once ctx is done
// and the requests in flight are answered, or as soon as the server fails.
func serve(ctx context.Context, out io.Writer, addr string, page []byte) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(page)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: shutdownTimeout}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	if _, err := fmt.Fprintf(out, "http://%s/\n", ln.Addr()); err != nil {
		_ = srv.Close()
		return fmt.Errorf("print address: %w", err)
	}
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	// The command's context is done, so the shutdown gets a context of its own.
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// vocabularyOutput is how the vocabulary leaves the command: in format, to file when
// given, else to the output, or, for html, served on addr.
type vocabularyOutput struct {
	format string
	addr   string
	file   string
}

func (o vocabularyOutput) check() error {
	switch o.format {
	case formatHTML, formatJSON, formatYAML:
		return nil
	default:
		return fmt.Errorf("unknown format %q: use %s, %s or %s", o.format, formatHTML, formatJSON, formatYAML)
	}
}
