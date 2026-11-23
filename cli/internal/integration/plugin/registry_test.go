package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

func TestNewGrpcRegistry(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, home, elsewhere string) map[string]config.Plugin
		want    func(home, elsewhere string) map[string]string // name ⇒ path
		wantErr string
	}{
		{
			name:  "none declared",
			setup: func(*testing.T, string, string) map[string]config.Plugin { return nil },
			want:  func(string, string) map[string]string { return map[string]string{} },
		},
		{
			name: "relative to the plugin home, or absolute",
			setup: func(t *testing.T, home, elsewhere string) map[string]config.Plugin {
				write(t, filepath.Join(home, "plugin", "registry.plugin"), 0o755)
				write(t, filepath.Join(home, "plugin", "acme", "nexus"), 0o755)
				write(t, filepath.Join(elsewhere, "argo"), 0o755)
				return map[string]config.Plugin{
					"registry": {File: "registry.plugin", Settings: map[string]any{"url": "https://nexus.local"}},
					"nexus":    {File: "acme/nexus"},
					"argo":     {File: filepath.Join(elsewhere, "argo")},
				}
			},
			want: func(home, elsewhere string) map[string]string {
				return map[string]string{
					"registry": filepath.Join(home, "plugin", "registry.plugin"),
					"nexus":    filepath.Join(home, "plugin", "acme", "nexus"),
					"argo":     filepath.Join(elsewhere, "argo"),
				}
			},
		},
		{
			name: "a symlink to a plugin",
			setup: func(t *testing.T, home, elsewhere string) map[string]config.Plugin {
				write(t, filepath.Join(elsewhere, "registry"), 0o755)
				require.NoError(t, os.MkdirAll(filepath.Join(home, "plugin"), 0o755))
				require.NoError(t, os.Symlink(filepath.Join(elsewhere, "registry"), filepath.Join(home, "plugin", "registry.plugin")))
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			want: func(home, _ string) map[string]string {
				return map[string]string{"registry": filepath.Join(home, "plugin", "registry.plugin")}
			},
		},
		{
			name: "a missing file",
			setup: func(*testing.T, string, string) map[string]config.Plugin {
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantErr: `plugin "registry": file: stat`,
		},
		{
			name: "a directory",
			setup: func(t *testing.T, home, _ string) map[string]config.Plugin {
				require.NoError(t, os.MkdirAll(filepath.Join(home, "plugin", "registry.plugin"), 0o755))
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantErr: "registry.plugin is a directory, not a file",
		},
		{
			name: "a file that cannot be executed",
			setup: func(t *testing.T, home, _ string) map[string]config.Plugin {
				write(t, filepath.Join(home, "plugin", "registry.plugin"), 0o644)
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantErr: "registry.plugin is not executable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, elsewhere := t.TempDir(), t.TempDir()
			cfg := config.Configuration{Home: home, Plugins: tt.setup(t, home, elsewhere), Types: map[string]config.Type{"environment": {Type: config.TypeString}}}
			var r *GrpcRegistry

			// Act
			err := fx.New(graph(cfg), fx.Populate(&r)).Err()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			got := make(map[string]string, len(r.plugins))
			for name, p := range r.plugins {
				f, ok := p.factory.(*GrpcBasedExtensionFactory)
				require.True(t, ok, "got %T", p.factory)
				got[name] = f.path
				assert.Equal(t, extension.Configuration{Settings: cfg.Plugins[name].Settings}, p.settings, name)
			}
			assert.Equal(t, tt.want(home, elsewhere), got)
			assert.False(t, r.configure, "a graph without WithConfigure only launches")
		})
	}
}

func ptr[T any](v T) *T { return &v }

// started returns a registry whose plugins, by name, launch as exts, but those
// launchErr fails, each with the settings {name: <name>}.
func started(t *testing.T, exts map[string]*MockBasedExtension, launchErr map[string]error) *GrpcRegistry {
	t.Helper()
	r := &GrpcRegistry{plugins: map[string]declaredPlugin{}}
	for name, ext := range exts {
		f := &MockBasedExtensionFactory{}
		f.On("Launch").Return(ext, launchErr[name])
		r.plugins[name] = declaredPlugin{factory: f, settings: settingsOf(name)}
	}
	return r
}

func settingsOf(name string) extension.Configuration {
	return extension.Configuration{Settings: map[string]any{"name": name}}
}

// configurable is capable, and accepts its settings once, or fails with err.
func configurable(name string, err error, patterns ...string) *MockBasedExtension {
	ext := capable(patterns...)
	ext.On("Configure", mock.Anything, settingsOf(name)).Return(err).Once()
	return ext
}

func capable(patterns ...string) *MockBasedExtension {
	exprs := make([]expression.Expression, 0, len(patterns))
	for _, p := range patterns {
		exprs = append(exprs, expression.MustParse(p))
	}
	return capableOf(exprs...)
}

func capableOf(exprs ...expression.Expression) *MockBasedExtension {
	ext := &MockBasedExtension{}
	capabilities := make([]extension.Capability, 0, len(exprs))
	for _, e := range exprs {
		capabilities = append(capabilities, extension.Capability{Expression: e, Operation: "/acme.v1.Service/" + e.Text})
	}
	ext.On("Capabilities", mock.Anything).Return(capabilities, nil)
	ext.On("Close").Return(nil)
	return ext
}

func TestGrpcRegistryStart(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name         string
		exts         func() map[string]*MockBasedExtension
		launchErr    map[string]error
		configure    bool
		wantPatterns []string
		// wantConfigures is how many times each plugin is configured.
		wantConfigures int
		wantErr        string
		wantClosed     []string
	}{
		{
			name: "every plugin's sentences, plugins in name order",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"registry": capable(`the image "{string}" should exist`), "nexus": capable(`the package "{string}" should have version "{string}"`)}
			},
			wantPatterns: []string{`the package "{string}" should have version "{string}"`, `the image "{string}" should exist`},
		},
		{
			name: "every plugin configured with its settings once all launched",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"registry": configurable("registry", nil, `the image "{string}" should exist`), "nexus": configurable("nexus", nil, `x`)}
			},
			configure:      true,
			wantPatterns:   []string{`x`, `the image "{string}" should exist`},
			wantConfigures: 1,
		},
		{
			name: "settings a plugin rejects stop every launched plugin",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"a": configurable("a", errBoom, `x`), "b": capable(`y`)}
			},
			configure:  true,
			wantErr:    `plugin "a": boom`,
			wantClosed: []string{"a", "b"},
		},
		{
			name: "a plugin that does not start",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"a": capable(`x`), "b": nil}
			},
			launchErr:  map[string]error{"b": errBoom},
			wantErr:    `plugin "b": boom`,
			wantClosed: []string{"a"},
		},
		{
			name: "a plugin without capabilities",
			exts: func() map[string]*MockBasedExtension {
				ext := &MockBasedExtension{}
				ext.On("Capabilities", mock.Anything).Return(nil, errBoom)
				ext.On("Close").Return(nil)
				return map[string]*MockBasedExtension{"a": ext}
			},
			wantErr:    `plugin "a": boom`,
			wantClosed: []string{"a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			exts := tt.exts()
			r := started(t, exts, tt.launchErr)
			r.configure = tt.configure

			// Act
			err := r.start(t.Context())

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				for _, name := range tt.wantClosed {
					exts[name].AssertCalled(t, "Close")
				}
				assert.Empty(t, r.launched)
				return
			}
			require.NoError(t, err)
			for _, ext := range exts {
				ext.AssertNumberOfCalls(t, "Configure", tt.wantConfigures)
			}
			assert.Equal(t, tt.wantPatterns, launchedTexts(r))
		})
	}
}

// launchedTexts are the sentences r's launched plugins declare, in order.
func launchedTexts(r *GrpcRegistry) []string {
	var out []string
	for _, p := range r.launched {
		for _, c := range p.capabilities {
			out = append(out, c.Expression.Text)
		}
	}
	return out
}

func TestGrpcRegistryStop(t *testing.T) {
	// Arrange
	errBoom := errors.New("boom")
	a, b := &MockBasedExtension{}, &MockBasedExtension{}
	a.On("Close").Return(errBoom).Once()
	b.On("Close").Return(nil).Once()
	r := &GrpcRegistry{launched: []launchedPlugin{{name: "a", ext: a}, {name: "b", ext: b}}}

	// Act
	err := r.stop(t.Context())

	// Assert
	assert.ErrorIs(t, err, errBoom)
	mock.AssertExpectationsForObjects(t, a, b)
	assert.Empty(t, r.launched)
}

// typesOf are the built-in types and custom.
func typesOf(t *testing.T, custom map[string]config.Type) runtime.Types {
	t.Helper()
	types, err := runtime.NewTypes(custom)
	require.NoError(t, err)
	return types
}

func TestGrpcRegistryDefinitions(t *testing.T) {
	deploy := extension.Capability{
		Expression: expression.MustParse(`deploy to {environment}`), Operation: "/acme.v1.Service/Deploy",
		Description: "Deploys.", Example: `deploy to "prod"`,
	}
	unknown := extension.Capability{Expression: expression.Expression{Text: `job {name} exists`, Words: []string{"job ", " exists"}, Parameters: []expression.Parameter{{Name: "name", Type: "name"}}}}
	exists := extension.Capability{Expression: expression.MustParse(`the image "{string}" should exist`)}
	environment := map[string]config.Type{"environment": {Type: config.TypeString}}
	tests := []struct {
		name     string
		launched []launchedPlugin
		types    map[string]config.Type
		want     []integration.Definition
		wantErr  string
	}{
		{name: "before the plugins launch"},
		{
			name: "every launched plugin's sentence, an expectation from its plugin",
			launched: []launchedPlugin{
				{name: "deployer", capabilities: []extension.Capability{deploy}},
				{name: "registry", capabilities: []extension.Capability{exists}},
			},
			types: environment,
			want: []integration.Definition{
				{Keyword: "Then", Text: `deploy to {environment}`, Description: "Deploys.", Example: `deploy to "prod"`, Source: "deployer"},
				{Keyword: "Then", Text: `the image "{string}" should exist`, Source: "registry"},
			},
		},
		{
			name:     "a custom placeholder the configuration does not define",
			launched: []launchedPlugin{{name: "deployer", capabilities: []extension.Capability{deploy}}},
			wantErr:  `plugin "deployer": sentence "deploy to {environment}": runtime: "deploy to {environment}": {environment} is not a type the configuration defines`,
		},
		{
			name:     "a parameter type Sauron cannot capture",
			launched: []launchedPlugin{{name: "a", capabilities: []extension.Capability{unknown}}},
			wantErr:  `plugin "a": sentence "job {name} exists": runtime: "job {name} exists": {name} has no capture`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := &GrpcRegistry{launched: tt.launched}

			// Act
			got, err := r.Definitions(t.Context(), typesOf(t, tt.types))

			// Assert
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			for i := range got {
				assert.Equal(t, got[i].Text, got[i].Declaration.Text)
				assert.NotNil(t, got[i].Bind)
				got[i].Declaration, got[i].Bind = runtime.Declaration{}, nil
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// steps is a step registry that keeps the step function of every pattern.
type steps map[string]any

func (s steps) Step(expr, stepFunc any) {
	s[expr.(string)] = stepFunc //nolint:forcetypeassert // the registry passes strings
}

// bindAll binds r's sentences, declared against types, as the catalog does, with a
// binder that opens and seals shared around each step, as Sauron's.
func bindAll(t *testing.T, r *GrpcRegistry, types runtime.Types, shared *runtime.State) steps {
	t.Helper()
	definitions, err := r.Definitions(t.Context(), types)
	require.NoError(t, err)
	b := runtime.NewBinder(nil, runtime.WithStepScope(shared.Open, shared.Seal))
	bound := steps{}
	for _, d := range definitions {
		stepFunc, err := b.StepFunc(d.Declaration, d.Bind(integration.Scope{Shared: shared}))
		require.NoError(t, err)
		bound.Step(d.Declaration.Regexp, stepFunc)
	}
	return bound
}

// launched is a registry whose one plugin, name, has launched as ext with a sentence
// declaration invoking operation.
func launched(name string, ext Extension, declaration, operation string) *GrpcRegistry {
	return &GrpcRegistry{launched: []launchedPlugin{{name: name, ext: ext, capabilities: []extension.Capability{
		{Expression: expression.MustParse(declaration), Operation: operation},
	}}}}
}

func TestGrpcRegistryDefinitionsBind(t *testing.T) {
	errBoom, errFailed := errors.New("boom"), errors.New("the image does not exist")
	const declaration = `the image "{string}" should exist in registry "{string}"`
	const pattern = `^the image "((?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*|(?:[^"\\]|\\.)*)" should exist in registry "((?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*|(?:[^"\\]|\\.)*)"$`
	ref := step.GitRef{Branch: "main", SHA: "abc"}
	workflow := step.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name       string
		resp       extension.Response
		err        error
		wantErr    error
		wantMsg    string
		wantValues map[string]any
		wantFiles  map[string]string
	}{
		{name: "the sentence holds", wantValues: map[string]any{"tag": "1.0"}},
		{name: "the sentence fails", resp: extension.Response{Error: errFailed}, wantErr: errFailed, wantValues: map[string]any{"tag": "1.0"}},
		{name: "the plugin cannot check it", err: errBoom, wantErr: errBoom, wantValues: map[string]any{"tag": "1.0"}},
		{
			name: "its changes are applied in order",
			resp: extension.Response{Changes: []extension.Change{
				{Key: "digest", Value: "sha256:1", Action: extension.ActionSet},
				{Key: "tag", Action: extension.ActionUnset},
				{Key: "size", Value: int64(3), Action: extension.ActionSet},
			}},
			wantValues: map[string]any{"digest": "sha256:1", "size": int64(3)},
		},
		{
			name:       "a change with a key that is not a name fails the step",
			resp:       extension.Response{Changes: []extension.Change{{Key: "my-key", Value: "x", Action: extension.ActionSet}}},
			wantErr:    step.ErrKey,
			wantMsg:    `plugin "registry"`,
			wantValues: map[string]any{"tag": "1.0"},
		},
		{
			name: "its file changes are applied in order, after the values'",
			resp: extension.Response{
				Changes: []extension.Change{{Key: "digest", Value: "sha256:1", Action: extension.ActionSet}},
				FileChanges: []extension.FileChange{
					{Name: "log", Path: "/tmp/s/log.txt", Action: extension.ActionSet},
					{Name: "report", Action: extension.ActionUnset},
				},
			},
			wantValues: map[string]any{"tag": "1.0", "digest": "sha256:1"},
			wantFiles:  map[string]string{"log": "/tmp/s/log.txt"},
		},
		{
			name:       "a file outside the scenario's folder fails the step",
			resp:       extension.Response{FileChanges: []extension.FileChange{{Name: "log", Path: "/etc/passwd", Action: extension.ActionSet}}},
			wantErr:    step.ErrOutsideDir,
			wantMsg:    `plugin "registry"`,
			wantValues: map[string]any{"tag": "1.0"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			wantFiles := tt.wantFiles
			if wantFiles == nil {
				wantFiles = map[string]string{"report": "/tmp/s/report.json"}
			}
			shared := runtime.NewState()
			shared.WithDir("/tmp/s")
			require.NoError(t, shared.Open())
			require.NoError(t, shared.SetFile("report", "report.json"))
			require.NoError(t, shared.Set("tag", "1.0"))
			require.NoError(t, shared.WithGitRef(ref))
			require.NoError(t, shared.WithWorkflow(workflow))
			shared.Seal()
			ext := &MockBasedExtension{}
			ext.On("Execute", mock.Anything, extension.Request{
				Input: extension.Input{
					Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: &ref, Workflow: &workflow,
					Files: extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"}),
				},
				Method:    "/acme.v1.Registry/ImageShouldExist",
				Arguments: []any{"x:1", "internal"},
			}).Return(tt.resp, tt.err).Once()
			r := launched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldExist")

			// Act
			bound := bindAll(t, r, typesOf(t, nil), shared)
			stepFunc, ok := bound[pattern].(func(context.Context, string, string) (context.Context, error))
			require.True(t, ok, "got %T", bound[pattern])
			ctx, err := stepFunc(t.Context(), "x:1", "internal")

			// Assert
			assert.Equal(t, t.Context(), ctx)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantValues, shared.Snapshot())
			assert.Equal(t, wantFiles, shared.Files())
			assert.ErrorIs(t, shared.Set("late", "x"), runtime.ErrSealed, "sealed once the step ends")
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcRegistryDefinitionsBindBeforeAnyAction(t *testing.T) {
	// Arrange
	const declaration = `the image "{string}" should exist`
	shared := runtime.NewState()
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{
		Input:     extension.Input{Values: extension.NewValues(map[string]any{}), Files: extension.NewFiles("", nil)},
		Method:    "/acme.v1.Registry/ImageShouldExist",
		Arguments: []any{"x:1"},
	}).Return(extension.Response{}, nil).Once()
	r := launched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldExist")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), shared)
	stepFunc, _ := bound[`^the image "((?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*|(?:[^"\\]|\\.)*)" should exist$`].(func(context.Context, string) (context.Context, error))
	_, err := stepFunc(t.Context(), "x:1")

	// Assert
	require.NoError(t, err)
	ext.AssertExpectations(t)
}

func write(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), perm))
}

func TestGrpcRegistryDefinitionsSendTypedValues(t *testing.T) {
	// Arrange
	const declaration = `the image "{string}" should be at most {size} in {table}`
	table := &godog.Table{Rows: []*messages.PickleTableRow{
		{Cells: []*messages.PickleTableCell{{Value: "registry"}}},
		{Cells: []*messages.PickleTableCell{{Value: "internal"}}},
	}}
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{Input: extension.Input{Values: extension.NewValues(map[string]any{}), Files: extension.NewFiles("", nil)}, Method: "/acme.v1.Registry/ImageShouldBeAtMost", Arguments: []any{
		"x:1", step.Size(1_500_000), step.Table{Header: []string{"registry"}, Rows: [][]string{{"internal"}}},
	}}).Return(extension.Response{}, nil).Once()
	r := launched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldBeAtMost")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), runtime.NewState())
	require.Len(t, bound, 1)
	var stepFunc func(context.Context, string, string, *godog.Table) (context.Context, error)
	for _, f := range bound {
		stepFunc, _ = f.(func(context.Context, string, string, *godog.Table) (context.Context, error))
	}
	require.NotNil(t, stepFunc)
	_, err := stepFunc(t.Context(), "x:1", "1.5MB", table)

	// Assert
	require.NoError(t, err)
	ext.AssertExpectations(t)
}

func TestGrpcRegistryDefinitionsFailAValueThatDoesNotConvert(t *testing.T) {
	// Arrange
	const declaration = `the log should match "{regexp}"`
	r := launched("logs", &MockBasedExtension{}, declaration, "/acme.v1.Logs/Match")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), runtime.NewState())
	stepFunc, _ := bound[`^the log should match "((?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*|(?:[^"\\]|\\.)*)"$`].(func(context.Context, string) (context.Context, error))
	_, err := stepFunc(t.Context(), "(unclosed")

	// Assert
	assert.ErrorContains(t, err, `{regexp} "(unclosed"`)
}

const deployerService = "acme.deployer.v1.DeployerService"

// deployer is a plugin whose sentence takes custom placeholders, as a plugin author
// writes it: its operation takes their base values.
type deployer struct {
	mock.Mock
}

func (d *deployer) Close() error { return nil }

func (d *deployer) Deploy(_ context.Context, _ extension.Request, service, environment string, replicas int) (extension.Response, error) {
	return extension.Response{}, d.Called(service, environment, replicas).Error(0)
}

// TestGrpcRegistryCustomTypes runs a plugin's sentence with custom placeholders end to
// end: the plugin served in process, the registry resolving them against the
// configuration's types, the binder checking each value before the operation.
func TestGrpcRegistryCustomTypes(t *testing.T) {
	const pattern = `^"((?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*|(?:[^"\\]|\\.)*)" is deployed to ((?:dev|prod|(?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*)) with ((?:-?\d+|(?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*)) replicas$`
	types := map[string]config.Type{
		"service":     {Type: config.TypeString, Pattern: "^[a-z]+$"},
		"environment": {Type: config.TypeString, Enum: []any{"dev", "prod"}},
		"replicas":    {Type: config.TypeInteger, Minimum: ptr(1.0), Maximum: ptr(5.0)},
	}
	tests := []struct {
		name     string
		captures []string
		setup    func(*deployer)
		wantErr  string
	}{
		{
			name:     "the operation receives the base values",
			captures: []string{"api", "prod", "3"},
			setup:    func(d *deployer) { d.On("Deploy", "api", "prod", 3).Return(nil).Once() },
		},
		{
			name:     "an integer the type refuses fails before the operation",
			captures: []string{"api", "prod", "9"},
			setup:    func(*deployer) {},
			wantErr:  `{replicas} "9": greater than 5`,
		},
		{
			name:     "a string the type refuses fails before the operation",
			captures: []string{"API", "dev", "1"},
			setup:    func(*deployer) {},
			wantErr:  `{service} "API": does not match ^[a-z]+$`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := &deployer{}
			tt.setup(d)
			factory := factoryOf(d, extension.Capability{
				Expression: expression.MustParse(`"{service}" is deployed to {environment} with {replicas} replicas`),
				Operation:  "/" + deployerService + "/Deploy",
			})
			client := serve(t, factory, nil, extension.WithService(deployerService, (*deployer)(nil)))
			plugins := &MockBasedExtensionFactory{}
			plugins.On("Launch").Return(client, nil)
			r := &GrpcRegistry{plugins: map[string]declaredPlugin{"deployer": {factory: plugins}}, configure: true}
			require.NoError(t, r.start(t.Context()))
			t.Cleanup(func() { _ = r.stop(t.Context()) })
			bound := bindAll(t, r, typesOf(t, types), runtime.NewState())
			stepFunc, ok := bound[pattern].(func(context.Context, string, string, string) (context.Context, error))
			require.True(t, ok, "got %v", bound)

			// Act
			_, err := stepFunc(t.Context(), tt.captures[0], tt.captures[1], tt.captures[2])

			// Assert
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
			d.AssertExpectations(t)
		})
	}
}
