package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

type grpcRegistry struct {
	plugins  map[string]declaredPlugin
	launcher launcher
	pool     pond.Pool
	mask     *config.SecretMask
	// envPrefix and environment are the configuration's: the prefix of every variable
	// and the <envPrefix>_PLUGIN_* variables set.
	envPrefix     string
	environment   map[string]string
	checkSettings bool
	configure     bool
	launched      []launchedPlugin
}

type (
	configureOnStart    bool
	skipSettingsOnStart bool
)

func newGrpcRegistry(in struct {
	fx.In
	Lifecycle    fx.Lifecycle
	Pool         pond.Pool `name:"plugins"`
	Config       config.Configuration
	Mask         *config.SecretMask
	Launch       launcher
	Configure    configureOnStart    `optional:"true"`
	SkipSettings skipSettingsOnStart `optional:"true"`
}) (*grpcRegistry, error) {
	cfg := in.Config
	plugins := make(map[string]declaredPlugin, len(cfg.Plugins))
	for alias, p := range cfg.Plugins {
		path, err := determineFileNameFrom(cfg.PluginHome(), p.File)
		if err != nil {
			return nil, fmt.Errorf("plugin %q: %w", alias, err)
		}
		plugins[alias] = declaredPlugin{settings: p.Settings, file: p.File, path: path}
	}
	r := &grpcRegistry{
		plugins: plugins, launcher: in.Launch, pool: in.Pool, mask: in.Mask,
		envPrefix: cfg.EnvPrefix, environment: cfg.PluginEnvironment,
		checkSettings: !bool(in.SkipSettings), configure: bool(in.Configure),
	}
	in.Lifecycle.Append(fx.Hook{OnStart: r.start, OnStop: r.stop})
	return r, nil
}

// Three stages: launch, settings, configure; a graph that skips the settings never
// configures. On error it stops every plugin it launched, since fx does not stop a hook
// whose start failed.
func (r *grpcRegistry) start(ctx context.Context) error {
	err := r.launch(ctx)
	if err == nil && r.checkSettings {
		err = r.resolveSettings()
		if err == nil && r.configure {
			err = r.configureAll(ctx)
		}
	}
	if err != nil {
		return errors.Join(err, r.stop(ctx))
	}
	return nil
}

// Every plugin is launched, on the pool, and every failure is reported, in alias order.
func (r *grpcRegistry) launch(ctx context.Context) error {
	aliases := slices.Sorted(maps.Keys(r.plugins))
	plugins := make([]launchedPlugin, len(aliases))
	errs := make([]error, len(aliases))
	group := r.pool.NewGroup()
	for i, alias := range aliases {
		// A panic stays in its alias's error: returned to the group, it would end Wait before the other starts.
		group.Submit(func() {
			errs[i] = recovered(func() (err error) {
				plugins[i], err = r.launchPlugin(ctx, alias)
				return err
			})()
		})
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
func (r *grpcRegistry) launchPlugin(ctx context.Context, alias string) (launchedPlugin, error) {
	ext, err := r.launcher(alias, r.plugins[alias].path)
	if err != nil {
		return launchedPlugin{}, fmt.Errorf("plugin %q: %w", alias, err)
	}
	p := launchedPlugin{alias: alias, ext: ext}
	c, err := ext.Capabilities(ctx)
	if err != nil {
		return p, fmt.Errorf("plugin %q: %w", alias, err)
	}
	p.capabilities, p.schema, p.metadata = c.sentences, c.schema, c.metadata
	return p, nil
}

// Every failure is reported: the variables' first, then by plugin and path. Every
// sensitive value met is added to the mask before then, a refused one included, except the
// value of a variable two settings share, which neither setting uses.
func (r *grpcRegistry) resolveSettings() error {
	schemas := make(map[string]extension.Schema, len(r.launched))
	for _, p := range r.launched {
		schemas[p.alias] = p.schema
	}
	environment, err := r.indexEnvironment(r.envPrefix, schemas, r.environment)
	errs := []error{err}
	var secrets []string
	for i, p := range r.launched {
		resolved := pluginSettings{
			variablePrefix: r.variablePrefix(r.envPrefix, p.alias),
			schema:         p.schema,
			configured:     r.plugins[p.alias].settings,
			environment:    environment[p.alias].text,
			refused:        environment[p.alias].refused,
			credentials:    r.configure,
		}.resolve()
		r.launched[i].settings = resolved.values
		secrets = append(secrets, resolved.secrets...)
		for _, d := range resolved.diagnostics {
			errs = append(errs, fmt.Errorf("plugin %q: settings: %w", p.alias, d))
		}
	}
	r.mask.Add(secrets...)
	return errors.Join(errs...)
}

func (r *grpcRegistry) configureAll(ctx context.Context) error {
	for _, p := range r.launched {
		if err := p.ext.Configure(ctx, extension.Configuration{Settings: p.settings}); err != nil {
			return fmt.Errorf("plugin %q: %w", p.alias, err)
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
				return nil, fmt.Errorf("plugin %q: sentence %q: %w", p.alias, c.Expression.Text, err)
			}
			op := operation{alias: p.alias, ext: p.ext, method: c.Operation}
			out = append(out, integration.Definition{
				Keyword: "Then", Text: c.Expression.Text, Description: c.Description, Example: c.Example,
				Source: p.alias, Declaration: d,
				Bind: func(s integration.Scope) runtime.Invoker {
					return runtime.InvokerFunc(func(ctx context.Context, args []any) error { return op.execute(ctx, s.Shared, args) })
				},
			})
		}
	}
	return out, nil
}

type operation struct {
	alias  string
	ext    pluginExtension
	method string
}

// Applies the changes the plugin made to the shared values, then those to the files, each in order.
func (o operation) execute(ctx context.Context, shared *runtime.State, args []any) error {
	resp, err := o.ext.Execute(ctx, extension.Request{Input: o.inputOf(shared), Method: o.method, Arguments: args})
	if err != nil {
		return fmt.Errorf("plugin %q: %w", o.alias, err)
	}
	for _, c := range resp.Changes {
		if c.Action == extension.ActionUnset {
			err = shared.Unset(c.Key)
		} else {
			err = shared.Set(c.Key, c.Value)
		}
		if err != nil {
			return fmt.Errorf("plugin %q: %w", o.alias, err)
		}
	}
	for _, c := range resp.FileChanges {
		if c.Action == extension.ActionUnset {
			err = shared.UnsetFile(c.Name)
		} else {
			err = shared.SetFile(c.Name, c.Path)
		}
		if err != nil {
			return fmt.Errorf("plugin %q: %w", o.alias, err)
		}
	}
	return resp.Error
}

func (o operation) inputOf(shared *runtime.State) extension.Input {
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

// recovered makes a panic of task its error, in the text pond's own recovery gives it: the tree's pools have none.
func recovered(task func() error) func() error {
	return func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				if e, ok := p.(error); ok {
					err = fmt.Errorf("%w: %w, %s", pond.ErrPanic, e, debug.Stack())
				} else {
					err = fmt.Errorf("%w: %v, %s", pond.ErrPanic, p, debug.Stack())
				}
			}
		}()
		return task()
	}
}

type declaredPlugin struct {
	// file is the configuration's value as written, path the file it resolves to.
	file     string
	path     string
	settings map[string]any
}

type launchedPlugin struct {
	alias        string
	ext          pluginExtension
	capabilities []extension.Capability
	schema       extension.Schema
	metadata     extension.Metadata
	// settings are the resolved ones Configure sends.
	settings map[string]any
}
