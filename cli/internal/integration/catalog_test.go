package integration

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func textsOf(definitions []Definition) []string {
	out := make([]string, len(definitions))
	for i, d := range definitions {
		out[i] = d.Text
	}
	return out
}

func TestCatalogDefinitions(t *testing.T) {
	tests := []struct {
		name                  string
		cfg                   config.Configuration
		wantGitOnly           error
		wantMergeRequestStart error
	}{
		{name: "GitLab's own CI carries out every sentence", cfg: gitCI},
		{name: "no engine selected is the repository's own CI", cfg: config.Configuration{}},
		{name: "no engine selected on GitHub is its own CI", cfg: config.Configuration{Repository: githubCI.Repository}, wantMergeRequestStart: ErrNoMergeRequestStart},
		{name: "GitHub's own CI keeps the start on a merge request, unsupported", cfg: githubCI, wantMergeRequestStart: ErrNoMergeRequestStart},
		{name: "another engine keeps the Git-only sentences, unsupported", cfg: argo, wantGitOnly: ErrNotGitEngine, wantMergeRequestStart: ErrNotGitEngine},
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
				switch {
				case s.mergeRequestStart:
					assert.ErrorIs(t, got[i].Unsupported, tt.wantMergeRequestStart)
				case s.gitOnly:
					assert.ErrorIs(t, got[i].Unsupported, tt.wantGitOnly)
				default:
					assert.NoError(t, got[i].Unsupported)
				}
			}
			assert.Equal(t, []string{"the service is deployed", "the service is up", `the release "{string}" should exist`}, textsOf(got[len(core):]))
			assert.Equal(t, []string{"deployer", "deployer", "releases"}, []string{got[len(core)].Source, got[len(core)+1].Source, got[len(core)+2].Source})
		})
	}
}

func TestCatalogLoadRefuses(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, types runtime.Types) []Source
		wantMsg string
	}{
		{
			name: "a plugin claiming a core sentence",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{coreSource{}, sourceOf(t, declared(t, types, "deployer", nil, "a commit is pushed"), nil)}
			},
			wantMsg: `integration: sentence "a commit is pushed" is declared by both "core" and "deployer"`,
		},
		{
			name: "two plugins claiming one sentence",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{
					sourceOf(t, declared(t, types, "registry", nil, "the image is pushed"), nil),
					sourceOf(t, declared(t, types, "deployer", nil, "the image is pushed"), nil),
				}
			},
			wantMsg: `integration: sentence "the image is pushed" is declared by both "deployer" and "registry"`,
		},
		{
			name: "a source that fails",
			setup: func(t *testing.T, _ runtime.Types) []Source {
				return []Source{coreSource{}, sourceOf(t, nil, errBoom)}
			},
			wantMsg: "boom",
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
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func TestCatalogCheck(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config.Configuration
		text    string
		wantMsg string
		wantErr error
	}{
		{name: "a step every engine carries out", cfg: argo, text: "the workflow is started on the branch"},
		{name: "a Git-only step on the repository's own CI", cfg: gitCI, text: "a workflow should be triggered"},
		{name: "a Git-only step with no engine selected", text: "no workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, text: "the workflow is started on the merge request", wantErr: ErrNotGitEngine},
		{name: "a start on the merge request on GitLab's own CI", cfg: gitCI, text: "the workflow is started on the merge request"},
		{name: "a start on the merge request with no repository named", text: "the workflow is started on the merge request"},
		{name: "a start on the merge request on GitHub's own CI", cfg: githubCI, text: "the workflow is started on the merge request", wantErr: ErrNoMergeRequestStart},
		{name: "a Git-only sentence inside another text", cfg: argo, text: "then a workflow should be triggered twice", wantErr: ErrUndefinedStep},
		{name: "a built-in value its type refuses", cfg: gitCI, text: "the workflow status should be DONE", wantErr: service.ErrUnknownStatus, wantMsg: `{status} "DONE": service: unknown status: "DONE"`},
		{name: "a regular expression that does not compile", cfg: gitCI, text: `job "build" log should match "(unclosed"`, wantMsg: `{regexp} "(unclosed": error parsing regexp`},
		{name: "a custom value its type refuses", cfg: gitCI, text: "scale to 6", wantMsg: `{replicas} "6": greater than 5`},
		{name: "a dynamic value is known only when the step runs", cfg: gitCI, text: "scale to {{ .Values.n }}"},
		{name: "a step no sentence matches", cfg: gitCI, text: "anything", wantErr: ErrUndefinedStep},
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
			if tt.wantErr == nil && tt.wantMsg == "" {
				assert.NoError(t, err)
				return
			}
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
			assert.ErrorContains(t, err, tt.wantMsg)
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
		name        string
		setup       func(t *testing.T, types runtime.Types) []Source
		engine      reflect.Type
		text        string
		args        []any
		want        []any
		wantErr     error
		wantBindMsg string
	}{
		{
			name: "a plugin's sentence, through the same binder",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{sourceOf(t, declared(t, types, "deployer", records, "scale to {replicas}"), nil)}
			},
			engine: typeOfEngine, text: "scale to {replicas}", args: []any{"3"}, want: []any{int64(3)},
		},
		{name: "a Git-only sentence on the repository's own CI", engine: typeOfGitEngine, text: "a workflow should be triggered"},
		{name: "a Git-only sentence on another engine fails", engine: typeOfEngine, text: "a workflow should be triggered", wantErr: ErrNotGitEngine},
		{name: "a start on the merge request on a CI that has one", engine: typeOfMergeRequestStarter, text: "the workflow is started on the merge request"},
		{name: "a start on the merge request on a CI that has none fails", engine: typeOfGitEngine, text: "the workflow is started on the merge request", wantErr: ErrNoMergeRequestStart},
		{name: "a start on the merge request on another engine fails", engine: typeOfEngine, text: "the workflow is started on the merge request", wantErr: ErrNotGitEngine},
		{
			name: "a method that does not fit its sentence is reported, the others bound",
			setup: func(t *testing.T, types runtime.Types) []Source {
				return []Source{sourceOf(t, declared(t, types, "misfit", takesNothing, `the misfit holds "{string}"`), nil)}
			},
			engine: typeOfEngine, text: "a commit is pushed", wantBindMsg: `expression: "the misfit holds \"{string}\"" has 1 values, the function takes 0`,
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
			scope, _ := scopeOf(tt.engine)
			steps := recorder{}

			// Act
			err := c.Bind(steps, runtime.NewBinder(nil, decoders()...), scope)

			// Assert
			if tt.wantBindMsg != "" {
				require.EqualError(t, err, tt.wantBindMsg)
			} else {
				require.NoError(t, err)
			}
			d := slices.IndexFunc(c.definitions, func(d Definition) bool { return d.Text == tt.text })
			require.GreaterOrEqual(t, d, 0)
			stepFunc, ok := steps[c.definitions[d].Declaration.Regexp]
			require.True(t, ok, "%q is not bound", tt.text)
			_, callErr := callStep(t, stepFunc, tt.args...)
			assert.ErrorIs(t, callErr, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

type exprRecorder []any

func (r *exprRecorder) Step(expr, _ any) { *r = append(*r, expr) }

func TestCatalogBindPassesTheCompiledMatcher(t *testing.T) {
	// Arrange
	c := loaded(t, gitCI, coreSource{})
	scope, _ := scopeOf(typeOfMergeRequestStarter)
	steps := exprRecorder{}

	// Act
	err := c.Bind(&steps, runtime.NewBinder(nil, decoders()...), scope)

	// Assert
	require.NoError(t, err)
	require.Len(t, steps, len(c.definitions))
	for i, d := range c.definitions {
		assert.Same(t, d.Declaration.Matcher(), steps[i], d.Text)
	}
}
