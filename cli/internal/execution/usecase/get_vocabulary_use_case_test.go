package usecase

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	integrationmock "github.com/raitonbl/sauron/cli/internal/execution/integration/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

var update = flag.Bool("update", false, "rewrite testdata/vocabulary.yaml and the REST adapter's samples of this package's output")

const (
	vocabularySamplePath = "testdata/vocabulary.yaml"
	vocabularySchemaPath = "../../../api/vocabulary/v1alpha1/vocabulary.schema.json"
)

var testBuild = config.BuildInfo{Name: "sauron", Version: "1.0.0", Hash: "0123abc"}

var gitlabOwnCIConfiguration = config.Configuration{
	Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local"},
	Engines:    map[string]config.Engine{"gitlab-ci": {Ref: config.RefRepository}},
	EngineName: "gitlab-ci",
	Types: map[string]config.Type{
		"environment": {Type: config.TypeString, Enum: []any{"dev", "staging", "prod"}, Description: "A deployment environment."},
	},
}

var githubOwnCIConfiguration = config.Configuration{
	Repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com"},
	Engines:    map[string]config.Engine{"actions": {Ref: config.RefRepository}},
	EngineName: "actions",
}

var argoConfiguration = config.Configuration{
	Repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com"},
	Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci"}},
	EngineName: "argo",
}

type pluginSentence struct {
	plugin string
	extension.Capability
}

var pluginSentences = []pluginSentence{
	{plugin: "deployer",
		Expression:  expression.MustParse(`the service is deployed to {environment}`),
		Description: "Checks the service's last deployment went to the environment.",
		Example:     `the service is deployed to staging`},
	{plugin: "auditor",
		Expression:  expression.MustParse(`the release "{string}" should have the tags {table}`),
		Description: "Checks the release carries every tag of the table.",
		Example:     "the release \"api:1.4.0\" should have the tags:\n  | name | value |\n  | team | core  |"},
}

// Built by the application's graph and read once it has started, with the plugins' sentences in the catalog.
func getVocabularyUseCaseOf(t *testing.T, cfg config.Configuration, plugins []pluginSentence) appusecase.UseCase[GetVocabularyRequest, *GetVocabularyResult] {
	t.Helper()
	types, err := runtime.NewParameterTypes(cfg.Types)
	require.NoError(t, err)
	definitions := make([]integration.SentenceDefinition, len(plugins))
	for i, p := range plugins {
		d, err := runtime.Declare(p.Expression, types)
		require.NoError(t, err)
		definitions[i] = integration.SentenceDefinition{
			Keyword: "Then", Text: p.Expression.Text, Description: p.Description, Example: p.Example, Source: p.plugin, Declaration: d,
		}
	}
	source := &integrationmock.MockBasedSentenceSource{}
	source.On("Definitions", mock.Anything, mock.Anything).Return(definitions, nil).Once()
	var (
		c  integration.SentenceCatalog
		ts runtime.ParameterTypes
	)
	app := fxtest.New(t,
		baseGraph(cfg),
		integration.NewFxOption(),
		integration.AsSentenceSource(func() *integrationmock.MockBasedSentenceSource { return source }),
		fx.Populate(&c, &ts),
	)
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	source.AssertExpectations(t)
	return newGetVocabularyUseCase(testBuild, cfg, c, ts)
}

func texts(sentences []VocabularySentence) []string {
	out := make([]string, len(sentences))
	for i, s := range sentences {
		out[i] = s.Text
	}
	return out
}

var gitOnly = []string{
	"the workflow is started on the merge request",
	"a workflow should be triggered",
	"no workflow should be triggered",
}

func TestGetVocabularyUseCaseExecute(t *testing.T) {
	tests := []struct {
		name         string
		cfg          config.Configuration
		wantMetadata VocabularyMetadata
		wantGitOnly  []string
		wantErr      error
	}{
		{
			name:         "GitLab's own CI has the Git-only sentences",
			cfg:          gitlabOwnCIConfiguration,
			wantMetadata: VocabularyMetadata{CLI: VocabularyCLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "gitlab", Engine: "gitlab-ci"},
			wantGitOnly:  gitOnly,
		},
		{
			name:         "GitHub's own CI has them but the start on the merge request",
			cfg:          githubOwnCIConfiguration,
			wantMetadata: VocabularyMetadata{CLI: VocabularyCLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "github", Engine: "actions"},
			wantGitOnly:  gitOnly[1:],
		},
		{
			name:         "another engine has none",
			cfg:          argoConfiguration,
			wantMetadata: VocabularyMetadata{CLI: VocabularyCLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "github", Engine: "argo"},
		},
		{name: "no engine selected", cfg: config.Configuration{Repository: gitlabOwnCIConfiguration.Repository}, wantErr: ErrVocabularyNoEngine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := getVocabularyUseCaseOf(t, tt.cfg, nil)

			// Act
			got, err := uc.Execute(t.Context(), GetVocabularyRequest{})

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, vocabularyAPIVersion, got.APIVersion)
			assert.Equal(t, vocabularyKind, got.Kind)
			assert.Equal(t, tt.wantMetadata, got.Metadata)
			for _, text := range gitOnly {
				assert.Equal(t, slices.Contains(tt.wantGitOnly, text), slices.Contains(texts(got.Spec.Sentences), text), text)
			}
			assert.NotEmpty(t, got.Spec.DynamicValues)
		})
	}
}

func TestGetVocabularyUseCaseExecuteDescribesEachSentence(t *testing.T) {
	tests := []struct {
		name string
		text string
		want VocabularySentence
	}{
		{
			name: "a core sentence with a table",
			text: "the workflow is started on the branch with the variables {table}",
			want: VocabularySentence{
				Keyword: "When", Text: "the workflow is started on the branch with the variables {table}", Source: "core", Parameters: []VocabularyParameter{},
				Block: &VocabularyBlock{Kind: "table", Columns: []VocabularyColumn{{Name: "name", Required: true, Type: "string"}, {Name: "value", Type: "string"}}},
			},
		},
		{
			name: "a core sentence with a doc string",
			text: `the file "{string}" is staged with {docstring}`,
			want: VocabularySentence{
				Keyword: "Given", Text: `the file "{string}" is staged with {docstring}`, Source: "core",
				Parameters: []VocabularyParameter{{Name: "string", Type: "string"}}, Block: &VocabularyBlock{Kind: "docstring"},
			},
		},
		{
			name: "a plugin's sentence is an expectation with its custom type",
			text: "the service is deployed to {environment}",
			want: VocabularySentence{
				Keyword: "Then", Text: "the service is deployed to {environment}", Source: "deployer",
				Description: pluginSentences[0].Description, Example: pluginSentences[0].Example,
				Parameters: []VocabularyParameter{{Name: "environment", Type: "environment"}},
			},
		},
		{
			name: "a plugin's table has no columns",
			text: `the release "{string}" should have the tags {table}`,
			want: VocabularySentence{
				Keyword: "Then", Text: `the release "{string}" should have the tags {table}`, Source: "auditor",
				Description: pluginSentences[1].Description, Example: pluginSentences[1].Example,
				Parameters: []VocabularyParameter{{Name: "string", Type: "string"}}, Block: &VocabularyBlock{Kind: "table"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := getVocabularyUseCaseOf(t, gitlabOwnCIConfiguration, pluginSentences)

			// Act
			got, err := uc.Execute(t.Context(), GetVocabularyRequest{})

			// Assert
			require.NoError(t, err)
			i := slices.Index(texts(got.Spec.Sentences), tt.text)
			require.GreaterOrEqual(t, i, 0)
			s := got.Spec.Sentences[i]
			if tt.want.Source == "core" {
				assert.NotEmpty(t, s.Description)
				assert.NotEmpty(t, s.Example)
				s.Description, s.Example = "", ""
			}
			assert.Equal(t, tt.want, s)
		})
	}
}

// A view with no project lists the sentence; its type, in no spec.types, reads "type defined per project".
func TestGetVocabularyUseCaseExecuteListsATypeDefinedPerProject(t *testing.T) {
	// Arrange
	uc := getVocabularyUseCaseOf(t, argoConfiguration, pluginSentences[:1])

	// Act
	got, err := uc.Execute(t.Context(), GetVocabularyRequest{})

	// Assert
	require.NoError(t, err)
	i := slices.Index(texts(got.Spec.Sentences), pluginSentences[0].Expression.Text)
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []VocabularyParameter{{Name: "environment", Type: "environment"}}, got.Spec.Sentences[i].Parameters)
	assert.False(t, slices.ContainsFunc(got.Spec.Types, func(t VocabularyType) bool { return t.Name == "environment" }))
}

func TestGetVocabularyUseCaseExecuteOrder(t *testing.T) {
	// Arrange
	uc := getVocabularyUseCaseOf(t, gitlabOwnCIConfiguration, pluginSentences)

	// Act
	got, err := uc.Execute(t.Context(), GetVocabularyRequest{})

	// Assert
	require.NoError(t, err)
	var names []string
	for _, ty := range got.Spec.Types {
		names = append(names, ty.Name)
	}
	assert.True(t, slices.IsSorted(names), names)
	assert.Contains(t, got.Spec.Types, VocabularyType{Name: "environment", Description: "A deployment environment.", Schema: map[string]any{"type": "string", "enum": []any{"dev", "staging", "prod"}, "description": "A deployment environment."}, Examples: []string{"dev", "staging", "prod"}})
	sorted := slices.IsSortedFunc(got.Spec.Sentences, func(a, b VocabularySentence) int {
		if a.Keyword != b.Keyword {
			return vocabularyKeywordOrder[a.Keyword] - vocabularyKeywordOrder[b.Keyword]
		}
		return strings.Compare(a.Text, b.Text)
	})
	assert.True(t, sorted)
	assert.Equal(t, "Given", got.Spec.Sentences[0].Keyword)
	assert.Equal(t, "Then", got.Spec.Sentences[len(got.Spec.Sentences)-1].Keyword)
}

// testdata/vocabulary.yaml is the document of the gitlab configuration with two plugins, which the page's tests render.
// Run with -update to rewrite it.
func TestGetVocabularyUseCaseExecuteMatchesTheSample(t *testing.T) {
	// Arrange
	uc := getVocabularyUseCaseOf(t, gitlabOwnCIConfiguration, pluginSentences)

	// Act
	got, err := uc.Execute(t.Context(), GetVocabularyRequest{})
	require.NoError(t, err)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	require.NoError(t, enc.Encode(got))
	require.NoError(t, enc.Close())

	// Assert
	if *update {
		require.NoError(t, os.WriteFile(vocabularySamplePath, out.Bytes(), 0o600))
	}
	want, err := os.ReadFile(vocabularySamplePath)
	require.NoError(t, err)
	assert.Equal(t, string(want), out.String())
}

func TestGetVocabularyUseCaseExecuteFollowsTheSchema(t *testing.T) {
	schema := compileVocabularySchema(t)
	tests := []struct {
		name    string
		cfg     config.Configuration
		plugins []pluginSentence
	}{
		{name: "gitlab with its own CI and plugins", cfg: gitlabOwnCIConfiguration, plugins: pluginSentences},
		{name: "argo, with a type defined per project", cfg: argoConfiguration, plugins: pluginSentences},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := getVocabularyUseCaseOf(t, tt.cfg, tt.plugins)
			got, err := uc.Execute(t.Context(), GetVocabularyRequest{})
			require.NoError(t, err)
			out, err := json.Marshal(got)
			require.NoError(t, err)
			instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(out))
			require.NoError(t, err)

			// Act
			err = schema.Validate(instance)

			// Assert
			assert.NoError(t, err)
		})
	}
}

func TestVocabularySchemaRefusesAnotherDocument(t *testing.T) {
	schema := compileVocabularySchema(t)
	tests := []struct {
		name     string
		document string
		wantMsg  string
	}{
		{name: "another kind", wantMsg: "at '/kind': value must be 'Vocabulary'", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"Configuration","metadata":{"cli":{"version":"","hash":""},"repository":"","engine":""},"spec":{"types":[],"dynamicValues":[],"sentences":[]}}`},
		{name: "an unknown key", wantMsg: "additional properties 'extra' not allowed", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"Vocabulary","metadata":{"cli":{"version":"","hash":""},"repository":"","engine":""},"spec":{"types":[],"dynamicValues":[],"sentences":[]},"extra":1}`},
		{name: "a sentence without a keyword", wantMsg: "at '/spec/sentences/0': missing property 'keyword'", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"Vocabulary","metadata":{"cli":{"version":"","hash":""},"repository":"","engine":""},"spec":{"types":[],"dynamicValues":[],"sentences":[{"text":"a","description":"","example":"a","source":"core","parameters":[]}]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(tt.document))
			require.NoError(t, err)

			// Act
			err = schema.Validate(instance)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func compileVocabularySchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path, err := filepath.Abs(vocabularySchemaPath)
	require.NoError(t, err)
	schema, err := jsonschema.NewCompiler().Compile(path)
	require.NoError(t, err)
	return schema
}

func TestVocabularyTypesOf(t *testing.T) {
	// Arrange
	ts, err := runtime.NewParameterTypes(map[string]config.Type{"environment": {Type: config.TypeString, Enum: []any{"dev"}, Description: "Where."}})
	require.NoError(t, err)

	// Act
	got := (&getVocabularyUseCase{}).vocabularyTypesOf(ts)

	// Assert
	require.Len(t, got, len(ts.All()))
	for i, want := range ts.All() {
		assert.Equal(t, VocabularyType{Name: want.Name, Description: want.Description, Schema: want.Schema, Examples: want.Examples, Builtin: want.Builtin}, got[i])
	}
	assert.Contains(t, got, VocabularyType{Name: "environment", Description: "Where.", Schema: map[string]any{"type": "string", "enum": []any{"dev"}, "description": "Where."}, Examples: []string{"dev"}})
	assert.Contains(t, got, VocabularyType{Name: "duration", Description: "A length of time, always bare, in Go's notation, such as 90s or 1h30m.", Schema: map[string]any{"type": "string", "format": "duration"}, Examples: []string{"90s", "1h30m"}, Builtin: true})
}

// The REST adapter's vocabulary sample is the document of the same configuration. Run with -update to rewrite it.
func TestGetVocabularyUseCaseMatchesTheRESTSample(t *testing.T) {
	// Arrange
	uc := getVocabularyUseCaseOf(t, gitlabOwnCIConfiguration, pluginSentences)

	// Act
	got, err := uc.Execute(t.Context(), GetVocabularyRequest{})

	// Assert
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, got.Encode(&out, "json"))
	v := jsontext.Value(out.Bytes())
	require.NoError(t, v.Indent(jsontext.WithIndent("  ")))
	assertMatchesRESTSample(t, "vocabulary.json", append(v, '\n'))
}
