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
	"github.com/delfimarime/hecate/cli/internal/integration/binding"
	"github.com/delfimarime/hecate/cli/internal/integration/state"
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
			cfg := config.Configuration{Home: home, Plugins: tt.setup(t, home, elsewhere)}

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
		})
	}
}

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
			wantErr:    `plugin "a": sentence "job {name} exists": binding: "job {name} exists": {name} has no capture`,
			wantClosed: []string{"a"},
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

// steps is a step registry that keeps the step function of every pattern.
type steps map[string]any

func (s steps) Step(expr, stepFunc any) {
	s[expr.(string)] = stepFunc //nolint:forcetypeassert // the registry passes strings
}

// openBinder returns a binder that opens and seals shared around each step, as Hecate's.
func openBinder(shared *state.State) *binding.Binder {
	return binding.NewBinder(nil, binding.WithStepScope(shared.Open, shared.Seal))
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
			shared := state.New()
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
				plugin:     "registry", ext: ext, declaration: binding.MustParse(declaration),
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
			assert.ErrorIs(t, shared.Set("late", "x"), state.ErrSealed, "sealed once the step ends")
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcRegistryBindToBeforeAnyAction(t *testing.T) {
	// Arrange
	const declaration = `the image {string} should exist`
	shared := state.New()
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{
		Input:     extension.Input{Values: extension.NewValues(map[string]any{})},
		Method:    "/acme.v1.Registry/ImageShouldExist",
		Arguments: []any{"x:1"},
	}).Return(extension.Response{}, nil).Once()
	d := binding.MustParse(declaration)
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
	d := binding.MustParse(declaration)
	r := &GrpcRegistry{expressions: []capability{{
		Capability: extension.Capability{Expression: expression.MustParse(declaration), Operation: "/acme.v1.Registry/ImageShouldBeAtMost"},
		plugin:     "registry", ext: ext, declaration: d,
	}}}
	bound := steps{}

	// Act
	shared := state.New()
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
	d := binding.MustParse(declaration)
	r := &GrpcRegistry{expressions: []capability{{
		Capability: extension.Capability{Expression: expression.MustParse(declaration), Operation: "/acme.v1.Logs/Match"},
		plugin:     "logs", ext: &MockBasedExtension{}, declaration: d,
	}}}
	bound := steps{}

	// Act
	shared := state.New()
	r.bind(bound, openBinder(shared), shared)
	stepFunc, _ := bound[d.Regexp].(func(context.Context, string) (context.Context, error))
	_, err := stepFunc(t.Context(), "(unclosed")

	// Assert
	assert.ErrorContains(t, err, `{regexp} "(unclosed"`)
}
