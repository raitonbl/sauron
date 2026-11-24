package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/alitto/pond/v2"
	"github.com/hashicorp/go-hclog"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

type grpcRegistry struct {
	plugins   map[string]declaredPlugin
	pool      pond.Pool
	configure bool
	launched  []launchedPlugin
}

type configureOnStart bool

type launcher func(name, path string) extensionFactory

func newLauncher(logger hclog.Logger, relay telemetry.Relay, tp trace.TracerProvider) launcher {
	return func(name, path string) extensionFactory {
		return newGrpcBasedExtensionFactory(path, logger.Named(name), relay, tp)
	}
}

func newGrpcRegistry(in struct {
	fx.In
	Lifecycle fx.Lifecycle
	Pool      pond.Pool
	Config    config.Configuration
	Launch    launcher
	Configure configureOnStart `optional:"true"`
}) (*grpcRegistry, error) {
	cfg := in.Config
	plugins := make(map[string]declaredPlugin, len(cfg.Plugins))
	for name, p := range cfg.Plugins {
		path, err := determineFileNameFrom(cfg.PluginHome(), p.File)
		if err != nil {
			return nil, fmt.Errorf("plugin %q: %w", name, err)
		}
		plugins[name] = declaredPlugin{
			settings: extension.Configuration{Settings: p.Settings},
			factory:  in.Launch(name, path),
		}
	}
	r := &grpcRegistry{plugins: plugins, pool: in.Pool, configure: bool(in.Configure)}
	in.Lifecycle.Append(fx.Hook{OnStart: r.start, OnStop: r.stop})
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

// On error it stops every plugin it launched, since fx does not stop a hook whose start
// failed.
func (r *grpcRegistry) start(ctx context.Context) error {
	err := r.launch(ctx)
	if err == nil && r.configure {
		err = r.configureAll(ctx)
	}
	if err != nil {
		return errors.Join(err, r.stop(ctx))
	}
	return nil
}

// Every plugin is launched, on the pool, and every failure is reported, in name order.
func (r *grpcRegistry) launch(ctx context.Context) error {
	names := slices.Sorted(maps.Keys(r.plugins))
	plugins := make([]launchedPlugin, len(names))
	errs := make([]error, len(names))
	group := r.pool.NewGroup()
	for i, name := range names {
		group.Submit(func() { plugins[i], errs[i] = r.launchPlugin(ctx, name) })
	}
	errs = append(errs, group.Wait())
	for _, p := range plugins {
		if p.ext != nil {
			r.launched = append(r.launched, p)
		}
	}
	return errors.Join(errs...)
}

// The plugin is returned with its error once it has started, so that it is stopped.
func (r *grpcRegistry) launchPlugin(ctx context.Context, name string) (launchedPlugin, error) {
	ext, err := r.plugins[name].factory.Launch()
	if err != nil {
		return launchedPlugin{}, fmt.Errorf("plugin %q: %w", name, err)
	}
	p := launchedPlugin{name: name, ext: ext}
	p.capabilities, err = ext.Capabilities(ctx)
	if err != nil {
		return p, fmt.Errorf("plugin %q: %w", name, err)
	}
	return p, nil
}

func (r *grpcRegistry) configureAll(ctx context.Context) error {
	for _, p := range r.launched {
		if err := p.ext.Configure(ctx, r.plugins[p.name].settings); err != nil {
			return fmt.Errorf("plugin %q: %w", p.name, err)
		}
	}
	return nil
}

func (r *grpcRegistry) stop(context.Context) error {
	var errs []error
	for _, p := range r.launched {
		errs = append(errs, p.ext.Close())
	}
	r.launched = nil
	return errors.Join(errs...)
}

func (r *grpcRegistry) Definitions(_ context.Context, types runtime.Types) ([]integration.Definition, error) {
	var out []integration.Definition
	for _, p := range r.launched {
		for _, c := range p.capabilities {
			d, err := runtime.Declare(c.Expression, types)
			if err != nil {
				return nil, fmt.Errorf("plugin %q: sentence %q: %w", p.name, c.Expression.Text, err)
			}
			op := operation{plugin: p.name, ext: p.ext, method: c.Operation}
			out = append(out, integration.Definition{
				Keyword: "Then", Text: c.Expression.Text, Description: c.Description, Example: c.Example,
				Source: p.name, Declaration: d,
				Bind: func(s integration.Scope) runtime.Invoker {
					return runtime.InvokerFunc(func(ctx context.Context, args []any) error { return op.execute(ctx, s.Shared, args) })
				},
			})
		}
	}
	return out, nil
}

type operation struct {
	plugin string
	ext    pluginExtension
	method string
}

// Applies the changes the plugin made to the shared values, then those to the files, each in order.
func (o operation) execute(ctx context.Context, shared sharedState, args []any) error {
	resp, err := o.ext.Execute(ctx, extension.Request{Input: inputOf(shared), Method: o.method, Arguments: args})
	if err != nil {
		return fmt.Errorf("plugin %q: %w", o.plugin, err)
	}
	for _, c := range resp.Changes {
		if c.Action == extension.ActionUnset {
			err = shared.Unset(c.Key)
		} else {
			err = shared.Set(c.Key, c.Value)
		}
		if err != nil {
			return fmt.Errorf("plugin %q: %w", o.plugin, err)
		}
	}
	for _, c := range resp.FileChanges {
		if c.Action == extension.ActionUnset {
			err = shared.UnsetFile(c.Name)
		} else {
			err = shared.SetFile(c.Name, c.Path)
		}
		if err != nil {
			return fmt.Errorf("plugin %q: %w", o.plugin, err)
		}
	}
	return resp.Error
}

func inputOf(shared sharedState) extension.Input {
	in := extension.Input{
		Values: extension.NewValues(shared.Snapshot()),
		Files:  extension.NewFiles(shared.Dir(), shared.Files()),
	}
	if ref, ok := shared.GitRef(); ok {
		in.GitRef = &ref
	}
	if w, ok := shared.Workflow(); ok {
		in.Workflow = &w
	}
	return in
}

type declaredPlugin struct {
	factory  extensionFactory
	settings extension.Configuration
}

type launchedPlugin struct {
	name         string
	ext          pluginExtension
	capabilities []extension.Capability
}
