package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx/fxtest"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/plugin-sdk/extension"
	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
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

			// Act
			lc := fxtest.NewLifecycle(t)
			registry, err := newGrpcRegistry(lc, hclog.NewNullLogger(), nil, noop.NewTracerProvider(), cfg)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			r, ok := registry.(*GrpcRegistry)
			require.True(t, ok, "got %T", registry)
			got := make(map[string]string, len(r.plugins))
			for name, p := range r.plugins {
				f, ok := p.factory.(*GrpcBasedExtensionFactory)
				require.True(t, ok, "got %T", p.factory)
				got[name] = f.path
				assert.Equal(t, extension.Configuration{Settings: cfg.Plugins[name].Settings}, p.settings, name)
			}
			assert.Equal(t, tt.want(home, elsewhere), got)
			assert.Contains(t, r.types, "environment", "the configuration's types resolve the custom placeholders")
		})
	}
}

func TestCustomTypes(t *testing.T) {
	tests := []struct {
		name     string
		typ      config.Type
		wantBase expression.Parameter
		valid    any
		invalid  any
	}{
		{name: "a string", typ: config.Type{Type: config.TypeString, MaxLength: ptr(3)}, wantBase: expression.Parameter{Type: "string"}, valid: "api", invalid: "frontend"},
		{name: "a string with an enum, by its values", typ: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}}, wantBase: expression.Parameter{Type: "enum", Choices: []string{"dev", "prod"}}, valid: "dev", invalid: "qa"},
		{name: "an integer", typ: config.Type{Type: config.TypeInteger, Maximum: ptr(5.0)}, wantBase: expression.Parameter{Type: "int"}, valid: int64(5), invalid: int64(6)},
		{name: "a number", typ: config.Type{Type: config.TypeNumber, Minimum: ptr(0.5)}, wantBase: expression.Parameter{Type: "float"}, valid: 0.5, invalid: 0.4},
		{name: "a boolean", typ: config.Type{Type: config.TypeBoolean, Enum: []any{true}}, wantBase: expression.Parameter{Type: "bool"}, valid: true, invalid: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := customTypes(map[string]config.Type{"custom": tt.typ})

			// Assert
			assert.Equal(t, tt.wantBase, got["custom"].Base)
			assert.NoError(t, got["custom"].Check(tt.valid))
			assert.Error(t, got["custom"].Check(tt.invalid))
		})
	}
}

func ptr[T any](v T) *T { return &v }

// started returns a registry whose plugins, by name, start as exts, but those newErr
// fails.
func started(t *testing.T, exts map[string]*MockBasedExtension, newErr map[string]error) *GrpcRegistry {
	t.Helper()
	r := &GrpcRegistry{plugins: map[string]declaredPlugin{}}
	for name, ext := range exts {
		f := &MockBasedExtensionFactory{}
		settings := extension.Configuration{Settings: map[string]any{"name": name}}
		f.On("New", mock.Anything, settings).Return(ext, newErr[name])
		r.plugins[name] = declaredPlugin{factory: f, settings: settings}
	}
	return r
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
		newErr       map[string]error
		types        map[string]config.Type
		wantPatterns []string
		wantErr      string
		wantClosed   []string
	}{
		{
			name: "every plugin's sentences, plugins in name order",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"registry": capable(`the image {string} should exist`), "nexus": capable(`the package {string} should have version {string}`)}
			},
			wantPatterns: []string{`the package {string} should have version {string}`, `the image {string} should exist`},
		},
		{
			name: "a sentence claimed twice stops the started plugins",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"a": capable(`x`), "b": capable(`x`)}
			},
			wantErr:    `plugin "b": sentence "x" is already claimed by plugin "a"`,
			wantClosed: []string{"a", "b"},
		},
		{
			name: "a parameter type Hecate cannot capture",
			exts: func() map[string]*MockBasedExtension {
				unknown := expression.Expression{Text: `job {name} exists`, Words: []string{"job ", " exists"}, Parameters: []expression.Parameter{{Name: "name", Type: "name"}}}
				return map[string]*MockBasedExtension{"a": capableOf(unknown)}
			},
			wantErr:    `plugin "a": sentence "job {name} exists": runtime: "job {name} exists": {name} has no capture`,
			wantClosed: []string{"a"},
		},
		{
			name: "a custom placeholder the configuration defines",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"deployer": capable(`deploy to {environment}`)}
			},
			types:        map[string]config.Type{"environment": {Type: config.TypeString}},
			wantPatterns: []string{`deploy to {environment}`},
		},
		{
			name: "a custom placeholder the configuration does not define",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"deployer": capable(`deploy to {environment}`)}
			},
			wantErr:    `plugin "deployer": sentence "deploy to {environment}": runtime: "deploy to {environment}": {environment} is not a type the configuration defines`,
			wantClosed: []string{"deployer"},
		},
		{
			name: "a plugin that does not start",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"a": capable(`x`), "b": nil}
			},
			newErr:     map[string]error{"b": errBoom},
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
			r := started(t, exts, tt.newErr)
			r.types = customTypes(tt.types)

			// Act
			err := r.start(t.Context())

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				for _, name := range tt.wantClosed {
					exts[name].AssertCalled(t, "Close")
				}
				assert.Empty(t, r.expressions)
				return
			}
			require.NoError(t, err)
			var patterns []string
			for _, e := range r.expressions {
				patterns = append(patterns, e.Expression.Text)
			}
			assert.Equal(t, tt.wantPatterns, patterns)
		})
	}
}

func TestGrpcRegistryStop(t *testing.T) {
	// Arrange
	errBoom := errors.New("boom")
	a, b := &MockBasedExtension{}, &MockBasedExtension{}
	a.On("Close").Return(errBoom).Once()
	b.On("Close").Return(nil).Once()
	r := &GrpcRegistry{extensions: []Extension{a, b}, expressions: []capability{{}}}

	// Act
	err := r.stop(t.Context())

	// Assert
	assert.ErrorIs(t, err, errBoom)
	mock.AssertExpectationsForObjects(t, a, b)
	assert.Empty(t, r.extensions)
	assert.Empty(t, r.expressions)
}

func TestGrpcRegistrySentences(t *testing.T) {
	deployer := &MockBasedExtension{}
	deployer.On("Capabilities", mock.Anything).Return([]extension.Capability{{
		Expression: expression.MustParse(`deploy to {string}`), Operation: "/acme.v1.Service/Deploy",
		Description: "Deploys.", Example: `deploy to "prod"`,
	}}, nil)
	tests := []struct {
		name  string
		start bool
		want  []Sentence
	}{
		{name: "before the plugins start"},
		{
			name:  "every started plugin's sentence, with its plugin",
			start: true,
			want: []Sentence{
				{Plugin: "deployer", Capability: extension.Capability{
					Expression: expression.MustParse(`deploy to {string}`), Operation: "/acme.v1.Service/Deploy",
					Description: "Deploys.", Example: `deploy to "prod"`,
				}},
				{Plugin: "registry", Capability: extension.Capability{Expression: expression.MustParse(`the image {string} should exist`), Operation: "/acme.v1.Service/the image {string} should exist"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := started(t, map[string]*MockBasedExtension{"deployer": deployer, "registry": capable(`the image {string} should exist`)}, nil)
			if tt.start {
				require.NoError(t, r.start(t.Context()))
			}

			// Act
			got := r.Sentences()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

// steps is a step registry that keeps the step function of every pattern.
type steps map[string]any

func (s steps) Step(expr, stepFunc any) {
	s[expr.(string)] = stepFunc //nolint:forcetypeassert // the registry passes strings
}

// openBinder returns a binder that opens and seals shared around each step, as Hecate's.
func openBinder(shared *runtime.State) *runtime.Binder {
	return runtime.NewBinder(nil, runtime.WithStepScope(shared.Open, shared.Seal))
}

func TestGrpcRegistryBindTo(t *testing.T) {
	errBoom, errFailed := errors.New("boom"), errors.New("the image does not exist")
	const declaration = `the image {string} should exist in registry {string}`
	const pattern = `^the image "((?:[^"\\]|\\.)*)" should exist in registry "((?:[^"\\]|\\.)*)"$`
	ref := step.GitRef{Branch: "main", SHA: "abc"}
	workflow := step.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name       string
		resp       extension.Response
		err        error
		wantErr    error
		wantMsg    string
		wantValues map[string]any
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			shared := runtime.NewState()
			require.NoError(t, shared.Open())
			require.NoError(t, shared.Set("tag", "1.0"))
			require.NoError(t, shared.WithGitRef(ref))
			require.NoError(t, shared.WithWorkflow(workflow))
			shared.Seal()
			ext := &MockBasedExtension{}
			ext.On("Execute", mock.Anything, extension.Request{
				Input:     extension.Input{Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: &ref, Workflow: &workflow},
				Method:    "/acme.v1.Registry/ImageShouldExist",
				Arguments: []any{"x:1", "internal"},
			}).Return(tt.resp, tt.err).Once()
			r := &GrpcRegistry{expressions: []capability{{
				Capability: extension.Capability{Expression: expression.MustParse(declaration), Operation: "/acme.v1.Registry/ImageShouldExist"},
				plugin:     "registry", ext: ext, declaration: runtime.MustParse(declaration),
			}}}
			bound := steps{}

			// Act
			r.bind(bound, openBinder(shared), shared)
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
			assert.ErrorIs(t, shared.Set("late", "x"), runtime.ErrSealed, "sealed once the step ends")
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcRegistryBindToBeforeAnyAction(t *testing.T) {
	// Arrange
	const declaration = `the image {string} should exist`
	shared := runtime.NewState()
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{
		Input:     extension.Input{Values: extension.NewValues(map[string]any{})},
		Method:    "/acme.v1.Registry/ImageShouldExist",
		Arguments: []any{"x:1"},
	}).Return(extension.Response{}, nil).Once()
	d := runtime.MustParse(declaration)
	r := &GrpcRegistry{expressions: []capability{{
		Capability: extension.Capability{Expression: expression.MustParse(declaration), Operation: "/acme.v1.Registry/ImageShouldExist"},
		plugin:     "registry", ext: ext, declaration: d,
	}}}
	bound := steps{}

	// Act
	r.bind(bound, openBinder(shared), shared)
	stepFunc, _ := bound[d.Regexp].(func(context.Context, string) (context.Context, error))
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

func TestGrpcRegistryBindToSendsTypedValues(t *testing.T) {
	// Arrange
	const declaration = `the image {string} should be at most {size} in {table}`
	table := &godog.Table{Rows: []*messages.PickleTableRow{
		{Cells: []*messages.PickleTableCell{{Value: "registry"}}},
		{Cells: []*messages.PickleTableCell{{Value: "internal"}}},
	}}
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{Input: extension.Input{Values: extension.NewValues(map[string]any{})}, Method: "/acme.v1.Registry/ImageShouldBeAtMost", Arguments: []any{
		"x:1", step.Size(1_500_000), step.Table{Header: []string{"registry"}, Rows: [][]string{{"internal"}}},
	}}).Return(extension.Response{}, nil).Once()
	d := runtime.MustParse(declaration)
	r := &GrpcRegistry{expressions: []capability{{
		Capability: extension.Capability{Expression: expression.MustParse(declaration), Operation: "/acme.v1.Registry/ImageShouldBeAtMost"},
		plugin:     "registry", ext: ext, declaration: d,
	}}}
	bound := steps{}

	// Act
	shared := runtime.NewState()
	r.bind(bound, openBinder(shared), shared)
	stepFunc, ok := bound[d.Regexp].(func(context.Context, string, string, *godog.Table) (context.Context, error))
	require.True(t, ok, "got %T", bound[d.Regexp])
	_, err := stepFunc(t.Context(), "x:1", "1.5MB", table)

	// Assert
	require.NoError(t, err)
	ext.AssertExpectations(t)
}

func TestGrpcRegistryBindToFailsAValueThatDoesNotConvert(t *testing.T) {
	// Arrange
	const declaration = `the log should match {regexp}`
	d := runtime.MustParse(declaration)
	r := &GrpcRegistry{expressions: []capability{{
		Capability: extension.Capability{Expression: expression.MustParse(declaration), Operation: "/acme.v1.Logs/Match"},
		plugin:     "logs", ext: &MockBasedExtension{}, declaration: d,
	}}}
	bound := steps{}

	// Act
	shared := runtime.NewState()
	r.bind(bound, openBinder(shared), shared)
	stepFunc, _ := bound[d.Regexp].(func(context.Context, string) (context.Context, error))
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

func (d *deployer) Capabilities(context.Context) ([]extension.Capability, error) {
	return []extension.Capability{{
		Expression: expression.MustParse(`{service} is deployed to {environment} with {replicas} replicas`),
		Operation:  "/" + deployerService + "/Deploy",
	}}, nil
}

func (d *deployer) Deploy(_ context.Context, _ extension.Request, service, environment string, replicas int) (extension.Response, error) {
	return extension.Response{}, d.Called(service, environment, replicas).Error(0)
}

// TestGrpcRegistryCustomTypes runs a plugin's sentence with custom placeholders end to
// end: the plugin served in process, the registry resolving them against the
// configuration's types, the binder checking each value before the operation.
func TestGrpcRegistryCustomTypes(t *testing.T) {
	const pattern = `^"((?:[^"\\]|\\.)*)" is deployed to (dev|prod) with (-?\d+|\{\{.+?\}\}) replicas$`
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
			factory := &MockBasedFactory{}
			factory.On("New", mock.Anything, mock.Anything).Return(d, nil)
			client := serve(t, factory, nil, extension.WithService(deployerService, (*deployer)(nil)))
			require.NoError(t, client.configure(t.Context(), extension.Configuration{}))
			plugins := &MockBasedExtensionFactory{}
			plugins.On("New", mock.Anything, mock.Anything).Return(client, nil)
			r := &GrpcRegistry{plugins: map[string]declaredPlugin{"deployer": {factory: plugins}}, types: customTypes(types)}
			require.NoError(t, r.start(t.Context()))
			t.Cleanup(func() { _ = r.stop(t.Context()) })
			shared := runtime.NewState()
			bound := steps{}
			r.bind(bound, openBinder(shared), shared)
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

func TestGrpcRegistryCheck(t *testing.T) {
	types := map[string]config.Type{
		"service":  {Type: config.TypeString, Pattern: "^[a-z]+$"},
		"replicas": {Type: config.TypeInteger, Minimum: ptr(1.0), Maximum: ptr(5.0)},
	}
	tests := []struct {
		name    string
		text    string
		wantErr []string
	}{
		{name: "values its types take", text: `"api" is deployed with 3 replicas`},
		{name: "each value its types refuse", text: `"API" is deployed with 9 replicas`, wantErr: []string{`{service} "API": does not match ^[a-z]+$`, `{replicas} "9": greater than 5`}},
		{name: "a dynamic value is known only when the step runs", text: `"api" is deployed with {{ .Values.n }} replicas`},
		{name: "a step no plugin's sentence matches", text: `the image "API" should exist`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := started(t, map[string]*MockBasedExtension{"deployer": capable(`{service} is deployed with {replicas} replicas`)}, nil)
			r.types = customTypes(types)
			require.NoError(t, r.start(t.Context()))

			// Act
			err := r.Check(tt.text)

			// Assert
			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
