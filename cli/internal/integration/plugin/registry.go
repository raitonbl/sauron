package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/hashicorp/go-hclog"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

// GrpcRegistry is the plugins the configuration declares, and the integration.Source
// of their sentences. They launch with the application, so their sentences are known
// before any scenario runs, and are configured then too when the graph asks for it
// (WithConfigure); they stop with the application.
type GrpcRegistry struct {
	plugins   map[string]declaredPlugin
	configure bool
	// launched are the plugins started, in name order, configured or not.
	launched []launchedPlugin
}

// configuring is true in a graph built with WithConfigure.
type configuring bool

// launcher returns the factory of the plugin name, whose binary is at path.
type launcher func(name, path string) ExtensionFactory

func newLauncher(logger hclog.Logger, relay telemetry.Relay, tp trace.TracerProvider) launcher {
	return func(name, path string) ExtensionFactory {
		return NewGrpcBasedExtensionFactory(path, logger.Named(name), relay, tp)
	}
}

// newGrpcRegistry resolves the declared plugins' files on the OS filesystem, not afero:
// the factory executes what it finds there.
func newGrpcRegistry(in struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    config.Configuration
	Launch    launcher
	Configure configuring `optional:"true"`
}) (*GrpcRegistry, error) {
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
	r := &GrpcRegistry{plugins: plugins, configure: bool(in.Configure)}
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

// start launches every plugin and collects its sentences, then configures them all
// when the graph asks for it. On error it stops every plugin it launched, since fx does
// not stop a hook whose start failed.
func (r *GrpcRegistry) start(ctx context.Context) error {
	err := r.launch(ctx)
	if err == nil && r.configure {
		err = r.configureAll(ctx)
	}
	if err != nil {
		return errors.Join(err, r.stop(ctx))
	}
	return nil
}

func (r *GrpcRegistry) launch(ctx context.Context) error {
	for _, name := range slices.Sorted(maps.Keys(r.plugins)) {
		if err := r.launchPlugin(ctx, name); err != nil {
			return fmt.Errorf("plugin %q: %w", name, err)
		}
	}
	return nil
}

func (r *GrpcRegistry) launchPlugin(ctx context.Context, name string) error {
	ext, err := r.plugins[name].factory.Launch()
	if err != nil {
		return err
	}
	r.launched = append(r.launched, launchedPlugin{name: name, ext: ext})
	capabilities, err := ext.Capabilities(ctx)
	if err != nil {
		return err
	}
	r.launched[len(r.launched)-1].capabilities = capabilities
	return nil
}

// configureAll sends each launched plugin its settings, in name order.
func (r *GrpcRegistry) configureAll(ctx context.Context) error {
	for _, p := range r.launched {
		if err := p.ext.Configure(ctx, r.plugins[p.name].settings); err != nil {
			return fmt.Errorf("plugin %q: %w", p.name, err)
		}
	}
	return nil
}

func (r *GrpcRegistry) stop(context.Context) error {
	var errs []error
	for _, p := range r.launched {
		errs = append(errs, p.ext.Close())
	}
	r.launched = nil
	return errors.Join(errs...)
}

// Definitions are the launched plugins' sentences, each plugin's in the order it
// declares them, plugins in name order. Each is an expectation, so Then, and calls its
// plugin's operation.
func (r *GrpcRegistry) Definitions(_ context.Context, types runtime.Types) ([]integration.Definition, error) {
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

// operation is the operation a plugin's sentence invokes.
type operation struct {
	plugin string
	ext    Extension
	method string
}

// execute calls the plugin with args and the scenario's shared values, files, Git ref
// and workflow, then applies the changes it made to the shared values, then those it
// made to the files, each in order.
func (o operation) execute(ctx context.Context, shared Shared, args []any) error {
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

func inputOf(shared Shared) extension.Input {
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
	factory  ExtensionFactory
	settings extension.Configuration
}

type launchedPlugin struct {
	name         string
	ext          Extension
	capabilities []extension.Capability
}
