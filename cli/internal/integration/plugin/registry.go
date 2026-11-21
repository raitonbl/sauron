package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"

	"github.com/cucumber/godog"
	"github.com/hashicorp/go-hclog"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/pkg/extension"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

var (
	typeOfError   = reflect.TypeFor[error]()
	typeOfString  = reflect.TypeFor[string]()
	typeOfContext = reflect.TypeFor[context.Context]()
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
		re, err := regexp.Compile(e.Pattern)
		if err != nil {
			return fmt.Errorf("sentence %q: %w", e.Pattern, err)
		}
		cache[e.Pattern] = name
		r.expressions = append(
			r.expressions,
			expression{Expression: e, plugin: name, ext: ext, args: re.NumSubexp()},
		)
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

func (r *GrpcRegistry) BindTo(sc *godog.ScenarioContext) {
	r.bind(sc)
}

func (r *GrpcRegistry) bind(sc interface{ Step(expr, stepFunc any) }) {
	for _, e := range r.expressions {
		sc.Step(e.Pattern, e.stepFunc())
	}
}

// stepFunc returns func(ctx, string × args) (context.Context, error): godog calls a
// step function with one typed parameter per capture group and has no variadic form.
func (e expression) stepFunc() any {
	in := make([]reflect.Type, e.args+1)
	in[0] = typeOfContext
	for i := 1; i < len(in); i++ {
		in[i] = typeOfString
	}
	typ := reflect.FuncOf(in, []reflect.Type{typeOfContext, typeOfError}, false)
	return reflect.MakeFunc(typ, func(values []reflect.Value) []reflect.Value {
		ctx, _ := values[0].Interface().(context.Context)
		args := make([]any, e.args)
		for i := range args {
			args[i] = values[i+1].String()
		}
		out := reflect.Zero(typeOfError)
		if err := e.check(ctx, args); err != nil {
			out = reflect.ValueOf(err)
		}
		return []reflect.Value{values[0], out}
	}).Interface()
}

func (e expression) check(ctx context.Context, args []any) error {
	resp, err := e.ext.Execute(ctx, extension.Request{Method: e.Operation, Arguments: args})
	if err != nil {
		return fmt.Errorf("plugin %q: %w", e.plugin, err)
	}
	return resp.Error
}

type declaredPlugin struct {
	factory  ExtensionFactory
	settings extension.Configuration
}

// expression is a sentence a started plugin checks.
type expression struct {
	args   int // the pattern's capture groups
	plugin string
	ext    Extension
	extension.Expression
}
