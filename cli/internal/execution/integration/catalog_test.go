package integration

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func textsOf(definitions []SentenceDefinition) []string {
	out := make([]string, len(definitions))
	for i, d := range definitions {
		out[i] = d.Text
	}
	return out
}

func TestSentenceCatalogDefinitions(t *testing.T) {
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
			sources := []sentenceSource{
				sourceOf(t, declared(t, types, "releases", nil, `the release "{string}" should exist`), nil),
				coreSource{},
				sourceOf(t, declared(t, types, "deployer", nil, "the service is deployed", "the service is up"), nil),
			}

			// Act
			got := loaded(t, tt.cfg, sources...).Definitions()

			// Assert
			require.Len(t, got, len(coreSentences)+3)
			for i, s := range coreSentences {
				assert.Equal(t, s.text, got[i].Text)
				assert.Equal(t, coreSourceName, got[i].Source)
				switch {
				case s.needsMergeRequestStarter:
					assert.ErrorIs(t, got[i].Unsupported, tt.wantMergeRequestStart)
				case s.needsGitEngine:
					assert.ErrorIs(t, got[i].Unsupported, tt.wantGitOnly)
				default:
					assert.NoError(t, got[i].Unsupported)
				}
			}
			assert.Equal(t, []string{"the service is deployed", "the service is up", `the release "{string}" should exist`}, textsOf(got[len(coreSentences):]))
			assert.Equal(t, []string{"deployer", "deployer", "releases"}, []string{got[len(coreSentences)].Source, got[len(coreSentences)+1].Source, got[len(coreSentences)+2].Source})
		})
	}
}

func TestSentenceCatalogLoadRefuses(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, types runtime.ParameterTypes) []sentenceSource
		wantMsg string
	}{
		{
			name: "a plugin claiming a core sentence",
			setup: func(t *testing.T, types runtime.ParameterTypes) []sentenceSource {
				return []sentenceSource{coreSource{}, sourceOf(t, declared(t, types, "deployer", nil, "a commit is pushed"), nil)}
			},
			wantMsg: `integration: sentence "a commit is pushed" is declared by both "core" and "deployer"`,
		},
		{
			name: "two plugins claiming one sentence",
			setup: func(t *testing.T, types runtime.ParameterTypes) []sentenceSource {
				return []sentenceSource{
					sourceOf(t, declared(t, types, "registry", nil, "the image is pushed"), nil),
					sourceOf(t, declared(t, types, "deployer", nil, "the image is pushed"), nil),
				}
			},
			wantMsg: `integration: sentence "the image is pushed" is declared by both "deployer" and "registry"`,
		},
		{
			name: "a source that fails",
			setup: func(t *testing.T, _ runtime.ParameterTypes) []sentenceSource {
				return []sentenceSource{coreSource{}, sourceOf(t, nil, errBoom)}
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
			err := (&sentenceCatalog{}).load(t.Context(), gitCI, types, sources)

			// Assert
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func TestSentenceCatalogCheck(t *testing.T) {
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
		{name: "a type only a project defines is left to UndefinedTypes", cfg: gitCI, text: "deploy to prod"},
		{name: "a step no sentence matches", cfg: gitCI, text: "anything", wantErr: ErrUndefinedStep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg
			cfg.Types = replicas
			plugin := sourceOf(t, declared(t, typesOf(t, cfg), "deployer", nil, "scale to {replicas}", "deploy to {environment}"), nil)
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

func TestSentenceCatalogUndefinedTypes(t *testing.T) {
	tests := []struct {
		name  string
		types map[string]config.Type
		want  []UndefinedType
	}{
		{
			name: "a project with no types lacks every type the configuration does not define",
			want: []UndefinedType{
				{Sentence: "deploy to {environment} in {region}", Type: "environment"},
				{Sentence: "deploy to {environment} in {region}", Type: "region"},
				{Sentence: "{environment} mirrors {environment}", Type: "environment"},
			},
		},
		{
			name:  "a project's type covers the sentences naming it",
			types: map[string]config.Type{"environment": {Type: config.TypeString}},
			want:  []UndefinedType{{Sentence: "deploy to {environment} in {region}", Type: "region"}},
		},
		{
			name:  "a project defining every type lacks none",
			types: map[string]config.Type{"environment": {Type: config.TypeString}, "region": {Type: config.TypeString}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := gitCI
			cfg.Types = replicas
			plugin := sourceOf(t, declared(t, typesOf(t, cfg), "deployer", nil,
				"scale to {replicas}", "deploy to {environment} in {region}", "{environment} mirrors {environment}"), nil)
			c := loaded(t, cfg, coreSource{}, plugin)

			// Act
			got := c.UndefinedTypes(tt.types)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSentenceCatalogBind(t *testing.T) {
	var got []any
	records := func(ScenarioScope) runtime.Invoker {
		return runtime.InvokerFunc(func(_ context.Context, values []any) error {
			got = values
			return nil
		})
	}
	takesNothing := func(ScenarioScope) runtime.Invoker {
		return runtime.Method(func(context.Context) error { return nil })
	}
	tests := []struct {
		name        string
		setup       func(t *testing.T, types runtime.ParameterTypes) []sentenceSource
		engine      reflect.Type
		text        string
		args        []any
		want        []any
		wantErr     error
		wantBindMsg string
	}{
		{
			name: "a plugin's sentence, through the same binder",
			setup: func(t *testing.T, types runtime.ParameterTypes) []sentenceSource {
				return []sentenceSource{sourceOf(t, declared(t, types, "deployer", records, "scale to {replicas}"), nil)}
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
			setup: func(t *testing.T, types runtime.ParameterTypes) []sentenceSource {
				return []sentenceSource{sourceOf(t, declared(t, types, "misfit", takesNothing, `the misfit holds "{string}"`), nil)}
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
			sources := []sentenceSource{coreSource{}}
			if tt.setup != nil {
				sources = append(sources, tt.setup(t, typesOf(t, cfg))...)
			}
			c := loaded(t, cfg, sources...)
			scope, _ := scopeOf(tt.engine)
			registry := newStepRegistry()

			// Act
			err := c.Bind(registry, runtime.NewBinder(nil, tableDecoders()...), scope)

			// Assert
			if tt.wantBindMsg != "" {
				require.EqualError(t, err, tt.wantBindMsg)
			} else {
				require.NoError(t, err)
			}
			d := slices.IndexFunc(c.definitions, func(d SentenceDefinition) bool { return d.Text == tt.text })
			require.GreaterOrEqual(t, d, 0)
			stepFunc, ok := stepsOf(registry)[c.definitions[d].Declaration.Regexp]
			require.True(t, ok, "%q is not bound", tt.text)
			_, callErr := callStep(t, stepFunc, tt.args...)
			assert.ErrorIs(t, callErr, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSentenceCatalogBindPassesTheCompiledMatcher(t *testing.T) {
	// Arrange
	c := loaded(t, gitCI, coreSource{})
	scope, _ := scopeOf(typeOfMergeRequestStarter)
	registry := newStepRegistry()

	// Act
	err := c.Bind(registry, runtime.NewBinder(nil, tableDecoders()...), scope)

	// Assert
	require.NoError(t, err)
	require.Len(t, registry.Calls, len(c.definitions))
	for i, d := range c.definitions {
		assert.Same(t, d.Declaration.Matcher(), registry.Calls[i].Arguments.Get(0), d.Text)
	}
}
