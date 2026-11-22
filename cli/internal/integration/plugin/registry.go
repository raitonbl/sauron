package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/cucumber/godog"
	"github.com/hashicorp/go-hclog"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/app/telemetry"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/plugin-sdk/extension"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// GrpcRegistry is the plugins the configuration declares. They start with the
// application, so their sentences are known before any scenario runs; every scenario
// binds those sentences; they stop with the application.
type GrpcRegistry struct {
	extensions  []Extension
	expressions []capability
	plugins     map[string]declaredPlugin
	// types resolve the custom placeholders of the plugins' sentences.
	types map[string]runtime.Custom
}

// newGrpcRegistry resolves the declared plugins' files on the OS filesystem, not afero:
// the factory executes what it finds there.
func newGrpcRegistry(
	lc fx.Lifecycle, logger hclog.Logger,
	relay telemetry.Relay, tp trace.TracerProvider, cfg config.Configuration,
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
	r := &GrpcRegistry{plugins: plugins, types: customTypes(cfg.Types)}
	lc.Append(fx.Hook{OnStart: r.start, OnStop: r.stop})
	return r, nil
}

// bases are the built-in placeholders each JSON Schema type of a custom type is written
// and delivered as.
var bases = map[string]string{
	config.TypeString: "string", config.TypeInteger: "int", config.TypeNumber: "float", config.TypeBoolean: "bool",
}

// customTypes are the configuration's types as the runtime captures them: a string with
// an enum by its values, like {enum:…}; any other type as its built-in placeholder.
func customTypes(types map[string]config.Type) map[string]runtime.Custom {
	out := make(map[string]runtime.Custom, len(types))
	for name, t := range types {
		base := expression.Parameter{Type: bases[t.Type]}
		if t.Type == config.TypeString && len(t.Enum) > 0 {
			base.Type = "enum"
			for _, e := range t.Enum {
				base.Choices = append(base.Choices, fmt.Sprint(e))
			}
		}
		out[name] = runtime.Custom{Base: base, Check: t.Checker()}
	}
	return out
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
	cache := map[string]string{} // sentence ⇒ plugin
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
	capabilities, err := ext.Capabilities(ctx)
	if err != nil {
		return err
	}
	for _, c := range capabilities {
		text := c.Expression.Text
		if other, ok := cache[text]; ok {
			return fmt.Errorf("sentence %q is already claimed by plugin %q", text, other)
		}
		d, err := runtime.Declare(c.Expression, r.types)
		if err != nil {
			return fmt.Errorf("sentence %q: %w", text, err)
		}
		cache[text] = name
		r.expressions = append(r.expressions, capability{Capability: c, plugin: name, ext: ext, declaration: d, match: regexp.MustCompile(d.Regexp)})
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

func (r *GrpcRegistry) Check(text string) error {
	for _, e := range r.expressions {
		if m := e.match.FindStringSubmatch(text); m != nil {
			return e.declaration.CheckCustom(m[1:])
		}
	}
	return nil
}

func (r *GrpcRegistry) Sentences() []Sentence {
	var out []Sentence
	for _, e := range r.expressions {
		out = append(out, Sentence{Plugin: e.plugin, Capability: e.Capability})
	}
	return out
}

func (r *GrpcRegistry) BindTo(sc *godog.ScenarioContext, b *runtime.Binder, shared Shared) {
	r.bind(sc, b, shared)
}

func (r *GrpcRegistry) bind(sc interface{ Step(expr, stepFunc any) }, b *runtime.Binder, shared Shared) {
	for _, e := range r.expressions {
		sc.Step(e.declaration.Regexp, b.StepFunc(e.declaration, func(ctx context.Context, args []any) error {
			return e.check(ctx, shared, args)
		}))
	}
}

// check calls the plugin with args and the scenario's shared values, Git ref and
// workflow, then applies the changes it made to the shared values, in order.
func (e capability) check(ctx context.Context, shared Shared, args []any) error {
	resp, err := e.ext.Execute(ctx, extension.Request{Input: inputOf(shared), Method: e.Operation, Arguments: args})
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

func inputOf(shared Shared) extension.Input {
	in := extension.Input{Values: extension.NewValues(shared.Snapshot())}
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

// capability is a sentence a started plugin checks.
type capability struct {
	declaration runtime.Declaration
	match       *regexp.Regexp
	plugin      string
	ext         Extension
	extension.Capability
}
