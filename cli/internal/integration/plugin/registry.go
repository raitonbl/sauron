package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/cucumber/godog"
	"github.com/hashicorp/go-hclog"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/pkg/extension"
	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// GrpcRegistry is the plugins the configuration declares. They start with the
// application, so their sentences are known before any scenario runs; every scenario
// binds those sentences; they stop with the application.
type GrpcRegistry struct {
	extensions  []Extension
	expressions []expression
	plugins     map[string]declaredPlugin
}

// newGrpcRegistry resolves the declared plugins' files on the OS filesystem, not afero:
// the factory executes what it finds there.
func newGrpcRegistry(
	lc fx.Lifecycle, logger hclog.Logger,
	relay tracing.Relay, tp trace.TracerProvider, cfg config.Configuration,
) (Registry, error) {
	plugins := make(map[string]declaredPlugin, len(cfg.Plugins))
	for name, p := range cfg.Plugins {
		path, err := determineFileNameFrom(cfg.PluginHome(), p.File)
		if err != nil {
			return nil, fmt.Errorf("plugin %q: %w", name, err)
		}
		plugins[name] = declaredPlugin{
			settings: extension.Configuration{Settings: p.Settings},
			factory:  NewGrpcBasedExtensionFactory(path, logger.Named(name), relay, tp),
		}
	}
	r := &GrpcRegistry{plugins: plugins}
	lc.Append(fx.Hook{OnStart: r.start, OnStop: r.stop})
	return r, nil
}

func determineFileNameFrom(home, file string) (string, error) {
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(home, file)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("file: %w", err)
	}
	switch {
	case info.IsDir():
		return "", fmt.Errorf("%s is a directory, not a file", path)
	case info.Mode().Perm()&0o111 == 0:
		return "", fmt.Errorf("%s is not executable", path)
	}
	return path, nil
}

// start starts every plugin and collects its sentences. On error it stops the plugins
// it started, since fx does not stop a hook whose start failed.
func (r *GrpcRegistry) start(ctx context.Context) error {
	cache := map[string]string{} // pattern ⇒ plugin
	for _, name := range slices.Sorted(maps.Keys(r.plugins)) {
		if err := r.startPlugin(ctx, cache, name, r.plugins[name]); err != nil {
			return errors.Join(fmt.Errorf("plugin %q: %w", name, err), r.stop(ctx))
		}
	}
	return nil
}

func (r *GrpcRegistry) startPlugin(ctx context.Context, cache map[string]string, name string, p declaredPlugin) error {
	ext, err := p.factory.New(ctx, p.settings)
	if err != nil {
		return err
	}
	r.extensions = append(r.extensions, ext)
	exprs, err := ext.Capabilities(ctx)
	if err != nil {
		return err
	}
	for _, e := range exprs {
		if other, ok := cache[e.Pattern]; ok {
			return fmt.Errorf("sentence %q is already claimed by plugin %q", e.Pattern, other)
		}
		d, err := notation.Parse(e.Pattern)
		if err != nil {
			return fmt.Errorf("sentence %q: %w", e.Pattern, err)
		}
		cache[e.Pattern] = name
		r.expressions = append(r.expressions, expression{Expression: e, plugin: name, ext: ext, declaration: d})
	}
	return nil
}

func (r *GrpcRegistry) stop(context.Context) error {
	var errs []error
	for _, ext := range r.extensions {
		errs = append(errs, ext.Close())
	}
	r.extensions, r.expressions = nil, nil
	return errors.Join(errs...)
}

func (r *GrpcRegistry) BindTo(sc *godog.ScenarioContext, b *notation.Binder, shared Shared) {
	r.bind(sc, b, shared)
}

func (r *GrpcRegistry) bind(sc interface{ Step(expr, stepFunc any) }, b *notation.Binder, shared Shared) {
	for _, e := range r.expressions {
		sc.Step(e.declaration.Regexp, b.StepFunc(e.declaration, func(ctx context.Context, args []any) error {
			return e.check(ctx, shared, args)
		}))
	}
}

// check calls the plugin with args and the scenario's shared values, Git ref and
// workflow, then applies the changes it made to the shared values, in order.
func (e expression) check(ctx context.Context, shared Shared, args []any) error {
	in, err := inputOf(shared)
	if err != nil {
		return fmt.Errorf("plugin %q: %w", e.plugin, err)
	}
	resp, err := e.ext.Execute(ctx, extension.Request{Input: in, Method: e.Operation, Arguments: args})
	if err != nil {
		return fmt.Errorf("plugin %q: %w", e.plugin, err)
	}
	for _, c := range resp.Changes {
		if c.Action == extension.ActionUnset {
			err = shared.Unset(c.Key)
		} else {
			err = shared.Set(c.Key, c.Value)
		}
		if err != nil {
			return fmt.Errorf("plugin %q: %w", e.plugin, err)
		}
	}
	return resp.Error
}

func inputOf(shared Shared) (extension.Input, error) {
	values, err := shared.Snapshot()
	if err != nil {
		return extension.Input{}, err //nolint:wrapcheck // the State's own error
	}
	in := extension.Input{Values: extension.NewValues(values)}
	ref, ok, err := shared.GitRef()
	if err != nil {
		return extension.Input{}, err //nolint:wrapcheck // the State's own error
	}
	if ok {
		in.GitRef = &ref
	}
	w, ok, err := shared.Workflow()
	if err != nil {
		return extension.Input{}, err //nolint:wrapcheck // the State's own error
	}
	if ok {
		in.Workflow = &w
	}
	return in, nil
}

type declaredPlugin struct {
	factory  ExtensionFactory
	settings extension.Configuration
}

// expression is a sentence a started plugin checks.
type expression struct {
	declaration notation.Declaration
	plugin      string
	ext         Extension
	extension.Expression
}
