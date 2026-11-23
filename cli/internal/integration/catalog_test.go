package integration

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

var (
	// gitCI selects the repository's own CI as the engine.
	gitCI = config.Configuration{Engines: map[string]config.Engine{"ci": {Ref: config.RefRepository}}, EngineName: "ci"}
	// argo selects an engine that is not the repository's own CI.
	argo = config.Configuration{Engines: map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows}}, EngineName: "argo"}
	// replicas defines a custom type for the plugins' sentences.
	replicas = map[string]config.Type{"replicas": {Type: config.TypeInteger, Maximum: new(5.0)}}
)

//go:fix inline
func ptr[T any](v T) *T { return new(v) }

// typesOf are the runtime.Types of cfg, as the graph builds them.
func typesOf(t *testing.T, cfg config.Configuration) runtime.Types {
	t.Helper()
	types, err := newTypes(cfg)
	require.NoError(t, err)
	return types
}

// declared are a plugin's sentences texts, declared against types and bound to bind.
func declared(t *testing.T, types runtime.Types, plugin string, bind func(Scope) runtime.Invoker, texts ...string) []Definition {
	t.Helper()
	out := make([]Definition, len(texts))
	for i, text := range texts {
		d, err := runtime.Declare(expression.MustParse(text), types)
		require.NoError(t, err)
		out[i] = Definition{Keyword: "Then", Text: text, Source: plugin, Declaration: d, Bind: bind}
	}
	return out
}

// sourceOf is a Source the catalog reads once, which returns definitions and err.
func sourceOf(t *testing.T, definitions []Definition, err error) *MockBasedSource {
	t.Helper()
	s := &MockBasedSource{}
	s.On("Definitions", mock.Anything, mock.Anything).Return(definitions, err).Once()
	t.Cleanup(func() { s.AssertExpectations(t) })
	return s
}

// loaded is the catalog of sources on cfg, read as the application's start does.
func loaded(t *testing.T, cfg config.Configuration, sources ...Source) *catalog {
	t.Helper()
	c := &catalog{}
	require.NoError(t, c.load(t.Context(), cfg, typesOf(t, cfg), sources))
	return c
}

func textsOf(definitions []Definition) []string {
	out := make([]string, len(definitions))
	for i, d := range definitions {
		out[i] = d.Text
	}
	return out
}

func TestCatalogDefinitions(t *testing.T) {
	tests := []struct {
		name            string
		cfg             config.Configuration
		wantUnsupported error
	}{
		{name: "the repository's own CI carries out the Git-only sentences", cfg: gitCI},
		{name: "no engine selected is the repository's own CI", cfg: config.Configuration{}},
		{name: "another engine keeps them, unsupported", cfg: argo, wantUnsupported: ErrNotGitEngine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types := typesOf(t, tt.cfg)
			sources := []Source{
				sourceOf(t, declared(t, types, "releases", nil, `the release "{string}" should exist`), nil),
				coreSource{},
				sourceOf(t, declared(t, types, "deployer", nil, "the service is deployed", "the service is up"), nil),
			}

			// Act
			got := loaded(t, tt.cfg, sources...).Definitions()

			// Assert
			require.Len(t, got, len(core)+3)
			for i, s := range core {
				assert.Equal(t, s.text, got[i].Text)
				assert.Equal(t, sourceCore, got[i].Source)
				if s.requires == GitEngine {
					assert.ErrorIs(t, got[i].Unsupported, tt.wantUnsupported)
				} else {
					assert.NoError(t, got[i].Unsupported)
				}
			}
			assert.Equal(t, []string{"the service is deployed", "the service is up", `the release "{string}" should exist`}, textsOf(got[len(core):]))
			assert.Equal(t, []string{"deployer", "deployer", "releases"}, []string{got[len(core)].Source, got[len(core)+1].Source, got[len(core)+2].Source})
		})
	}
}

func TestCatalogLoadRefuses(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name    string
		setup   func(t *testing.T, types runtime.Types) []Source
		wantErr string
	}{
		{
			name: "a plugin claiming a core sentence",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{coreSource{}, sourceOf(t, declared(t, types, "deployer", nil, "a commit is pushed"), nil)}
			},
			wantErr: `integration: sentence "a commit is pushed" is declared by both "core" and "deployer"`,
		},
		{
			name: "two plugins claiming one sentence",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{
					sourceOf(t, declared(t, types, "registry", nil, "the image is pushed"), nil),
					sourceOf(t, declared(t, types, "deployer", nil, "the image is pushed"), nil),
				}
			},
			wantErr: `integration: sentence "the image is pushed" is declared by both "deployer" and "registry"`,
		},
		{
			name: "a source that fails",
			setup: func(t *testing.T, _ runtime.Types) []Source {
				return []Source{coreSource{}, sourceOf(t, nil, errBoom)}
			},
			wantErr: "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types := typesOf(t, gitCI)
			sources := tt.setup(t, types)

			// Act
			err := (&catalog{}).load(t.Context(), gitCI, types, sources)

			// Assert
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestCatalogCheck(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config.Configuration
		text    string
		wantErr string
		wantIs  error
	}{
		{name: "a step every engine carries out", cfg: argo, text: "the workflow is started on the branch"},
		{name: "a Git-only step on the repository's own CI", cfg: gitCI, text: "a workflow should be triggered"},
		{name: "a Git-only step with no engine selected", text: "no workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, text: "the workflow is started on the merge request", wantIs: ErrNotGitEngine},
		{name: "a Git-only sentence inside another text", cfg: argo, text: "then a workflow should be triggered twice"},
		{name: "a built-in value its type refuses", cfg: gitCI, text: "the workflow status should be DONE", wantIs: service.ErrUnknownStatus, wantErr: `{status} "DONE": service: unknown status: "DONE"`},
		{name: "a regular expression that does not compile", cfg: gitCI, text: `job "build" log should match "(unclosed"`, wantErr: `{regexp} "(unclosed": error parsing regexp`},
		{name: "a custom value its type refuses", cfg: gitCI, text: "scale to 6", wantErr: `{replicas} "6": greater than 5`},
		{name: "a dynamic value is known only when the step runs", cfg: gitCI, text: "scale to {{ .Values.n }}"},
		{name: "a step no sentence matches", cfg: gitCI, text: "anything"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg
			cfg.Types = replicas
			plugin := sourceOf(t, declared(t, typesOf(t, cfg), "deployer", nil, "scale to {replicas}"), nil)
			c := loaded(t, cfg, coreSource{}, plugin)

			// Act
			err := c.Check(tt.text)

			// Assert
			if tt.wantErr == "" && tt.wantIs == nil {
				assert.NoError(t, err)
				return
			}
			if tt.wantIs != nil {
				assert.ErrorIs(t, err, tt.wantIs)
			}
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestCatalogBind(t *testing.T) {
	var got []any
	records := func(Scope) runtime.Invoker {
		return runtime.InvokerFunc(func(_ context.Context, values []any) error {
			got = values
			return nil
		})
	}
	takesNothing := func(Scope) runtime.Invoker {
		return runtime.Method(func(context.Context) error { return nil })
	}
	tests := []struct {
		name    string
		setup   func(t *testing.T, types runtime.Types) []Source
		git     bool
		text    string
		args    []any
		want    []any
		wantErr error
		wantBad string
	}{
		{
			name: "a plugin's sentence, through the same binder",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{sourceOf(t, declared(t, types, "deployer", records, "scale to {replicas}"), nil)}
			},
			text: "scale to {replicas}", args: []any{"3"}, want: []any{int64(3)},
		},
		{name: "a Git-only sentence on the repository's own CI", git: true, text: "a workflow should be triggered"},
		{name: "a Git-only sentence on another engine fails", text: "a workflow should be triggered", wantErr: ErrNotGitEngine},
		{
			name: "a method that does not fit its sentence is reported, the others bound",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{sourceOf(t, declared(t, types, "misfit", takesNothing, `the misfit holds "{string}"`), nil)}
			},
			text: "a commit is pushed", wantBad: `expression: "the misfit holds \"{string}\"" has 1 values, the function takes 0`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got = nil
			cfg := gitCI
			cfg.Types = replicas
			sources := []Source{coreSource{}}
			if tt.setup != nil {
				sources = append(sources, tt.setup(t, typesOf(t, cfg))...)
			}
			c := loaded(t, cfg, sources...)
			scope, _ := scopeOf(tt.git)
			steps := recorder{}

			// Act
			err := c.Bind(steps, runtime.NewBinder(nil, decoders()...), scope)

			// Assert
			if tt.wantBad != "" {
				require.EqualError(t, err, tt.wantBad)
			} else {
				require.NoError(t, err)
			}
			d := slices.IndexFunc(c.definitions, func(d Definition) bool { return d.Text == tt.text })
			require.GreaterOrEqual(t, d, 0)
			stepFunc, ok := steps[c.definitions[d].Declaration.Regexp]
			require.True(t, ok, "%q is not bound", tt.text)
			in := []reflect.Value{reflect.ValueOf(t.Context())}
			for _, a := range tt.args {
				in = append(in, reflect.ValueOf(a))
			}
			out := reflect.ValueOf(stepFunc).Call(in)
			callErr, _ := out[1].Interface().(error)
			assert.ErrorIs(t, callErr, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

// driverOf is a test driver of repository and engine, a GitEngine when engine is one.
func driverOf(repository service.Repository, engine service.Engine) builtin.Driver {
	c := &MockBasedCleaner{}
	c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Maybe()
	if g, ok := engine.(service.GitEngine); ok {
		return struct {
			service.Repository
			service.GitEngine
			Cleaner
			service.ArtifactSource
		}{repository, g, c, &servicemock.MockBasedArtifactSource{}}
	}
	return struct {
		service.Repository
		service.Engine
		Cleaner
		service.ArtifactSource
	}{repository, engine, c, &servicemock.MockBasedArtifactSource{}}
}
