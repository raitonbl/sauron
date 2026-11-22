package vocabulary

import (
	"bytes"
	"encoding/json"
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

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
	integrationmock "github.com/delfimarime/sauron/cli/internal/integration/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/usecase"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

var update = flag.Bool("update", false, "rewrite testdata/sample.yaml")

const (
	samplePath = "testdata/sample.yaml"
	schemaPath = "../../../api/vocabulary/v1alpha1/vocabulary.schema.json"
)

var build = config.BuildInfo{Name: "sauron", Version: "1.0.0", Hash: "0123abc"}

// gitlab is a configuration whose engine is the repository's own CI, with a custom type.
var gitlab = config.Configuration{
	Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local"},
	Engines:    map[string]config.Engine{"gitlab-ci": {Ref: config.RefRepository}},
	EngineName: "gitlab-ci",
	Types: map[string]config.Type{
		"environment": {Type: config.TypeString, Enum: []any{"dev", "staging", "prod"}, Description: "A deployment environment."},
	},
}

// argo is a configuration whose engine is not the repository's own CI.
var argo = config.Configuration{
	Repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com"},
	Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci"}},
	EngineName: "argo",
}

// pluginSentence is a sentence a plugin declares.
type pluginSentence struct {
	plugin string
	extension.Capability
}

var pluginSentences = []pluginSentence{
	{plugin: "deployer", Capability: extension.Capability{
		Expression:  expression.MustParse(`the service is deployed to {environment}`),
		Description: "Checks the service's last deployment went to the environment.",
		Example:     `the service is deployed to staging`,
	}},
	{plugin: "registry", Capability: extension.Capability{
		Expression:  expression.MustParse(`the image {string} should have the labels {table}`),
		Description: "Checks the image carries every label of the table.",
		Example:     "the image \"api:1.4.0\" should have the labels:\n  | name | value |\n  | team | core  |",
	}},
}

// newUseCase is the use case of cfg, on the graph's catalog and types with plugins'
// sentences, read once the application has started.
func newUseCase(t *testing.T, cfg config.Configuration, plugins []pluginSentence) usecase.UseCase[Request, *Result] {
	t.Helper()
	types, err := runtime.NewTypes(cfg.Types)
	require.NoError(t, err)
	definitions := make([]integration.Definition, len(plugins))
	for i, p := range plugins {
		d, err := runtime.Declare(p.Expression, types)
		require.NoError(t, err)
		definitions[i] = integration.Definition{
			Keyword: "Then", Text: p.Expression.Text, Description: p.Description, Example: p.Example, Source: p.plugin, Declaration: d,
		}
	}
	source := &integrationmock.MockBasedSource{}
	source.On("Definitions", mock.Anything, mock.Anything).Return(definitions, nil).Once()
	var (
		c  integration.Catalog
		ts runtime.Types
	)
	app := fxtest.New(t,
		fx.NopLogger,
		fx.Supply(cfg),
		integration.NewFxOptions(),
		integration.AsSource(func() *integrationmock.MockBasedSource { return source }),
		fx.Populate(&c, &ts),
	)
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	source.AssertExpectations(t)
	return NewUseCase(build, cfg, c, ts)
}

func texts(sentences []Sentence) []string {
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

func TestUseCaseExecute(t *testing.T) {
	tests := []struct {
		name          string
		cfg           config.Configuration
		wantMetadata  Metadata
		wantGitEngine bool
		wantErr       error
	}{
		{
			name:          "the repository's own CI has the Git-only sentences",
			cfg:           gitlab,
			wantMetadata:  Metadata{CLI: CLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "gitlab", Engine: "gitlab-ci"},
			wantGitEngine: true,
		},
		{
			name:         "another engine has none",
			cfg:          argo,
			wantMetadata: Metadata{CLI: CLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "github", Engine: "argo"},
		},
		{name: "no engine selected", cfg: config.Configuration{Repository: gitlab.Repository}, wantErr: ErrNoEngine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newUseCase(t, tt.cfg, nil)

			// Act
			got, err := uc.Execute(t.Context(), Request{})

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, apiVersion, got.APIVersion)
			assert.Equal(t, kind, got.Kind)
			assert.Equal(t, tt.wantMetadata, got.Metadata)
			for _, text := range gitOnly {
				assert.Equal(t, tt.wantGitEngine, slices.Contains(texts(got.Spec.Sentences), text), text)
			}
			assert.NotEmpty(t, got.Spec.DynamicValues)
		})
	}
}

func TestUseCaseExecuteDescribesEachSentence(t *testing.T) {
	tests := []struct {
		name string
		text string
		want Sentence
	}{
		{
			name: "a core sentence with a table",
			text: "the workflow is started on the branch with the variables {table}",
			want: Sentence{
				Keyword: "When", Text: "the workflow is started on the branch with the variables {table}", Source: "core", Parameters: []Parameter{},
				Block: &Block{Kind: "table", Columns: []Column{{Name: "name", Required: true, Type: "string"}, {Name: "value", Type: "string"}}},
			},
		},
		{
			name: "a core sentence with a doc string",
			text: "the file {string} is staged with {docstring}",
			want: Sentence{
				Keyword: "Given", Text: "the file {string} is staged with {docstring}", Source: "core",
				Parameters: []Parameter{{Name: "string", Type: "string"}}, Block: &Block{Kind: "docstring"},
			},
		},
		{
			name: "a plugin's sentence is an expectation with its custom type",
			text: "the service is deployed to {environment}",
			want: Sentence{
				Keyword: "Then", Text: "the service is deployed to {environment}", Source: "deployer",
				Description: pluginSentences[0].Description, Example: pluginSentences[0].Example,
				Parameters: []Parameter{{Name: "environment", Type: "environment"}},
			},
		},
		{
			name: "a plugin's table has no columns",
			text: "the image {string} should have the labels {table}",
			want: Sentence{
				Keyword: "Then", Text: "the image {string} should have the labels {table}", Source: "registry",
				Description: pluginSentences[1].Description, Example: pluginSentences[1].Example,
				Parameters: []Parameter{{Name: "string", Type: "string"}}, Block: &Block{Kind: "table"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newUseCase(t, gitlab, pluginSentences)

			// Act
			got, err := uc.Execute(t.Context(), Request{})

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

func TestUseCaseExecuteOrder(t *testing.T) {
	// Arrange
	uc := newUseCase(t, gitlab, pluginSentences)

	// Act
	got, err := uc.Execute(t.Context(), Request{})

	// Assert
	require.NoError(t, err)
	var names []string
	for _, ty := range got.Spec.Types {
		names = append(names, ty.Name)
	}
	assert.True(t, slices.IsSorted(names), names)
	assert.Contains(t, got.Spec.Types, Type{Name: "environment", Description: "A deployment environment.", Schema: map[string]any{"type": "string", "enum": []any{"dev", "staging", "prod"}, "description": "A deployment environment."}})
	sorted := slices.IsSortedFunc(got.Spec.Sentences, func(a, b Sentence) int {
		if a.Keyword != b.Keyword {
			return keywordOrder[a.Keyword] - keywordOrder[b.Keyword]
		}
		return strings.Compare(a.Text, b.Text)
	})
	assert.True(t, sorted)
	assert.Equal(t, "Given", got.Spec.Sentences[0].Keyword)
	assert.Equal(t, "Then", got.Spec.Sentences[len(got.Spec.Sentences)-1].Keyword)
}

// TestUseCaseExecuteMatchesTheSample keeps testdata/sample.yaml, the document of the
// gitlab configuration with two plugins, in YAML indented by two spaces, which the
// page's tests render. Run with -update to rewrite it.
func TestUseCaseExecuteMatchesTheSample(t *testing.T) {
	// Arrange
	uc := newUseCase(t, gitlab, pluginSentences)

	// Act
	got, err := uc.Execute(t.Context(), Request{})
	require.NoError(t, err)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	require.NoError(t, enc.Encode(got))
	require.NoError(t, enc.Close())

	// Assert
	if *update {
		require.NoError(t, os.WriteFile(samplePath, out.Bytes(), 0o600))
	}
	want, err := os.ReadFile(samplePath)
	require.NoError(t, err)
	assert.Equal(t, string(want), out.String())
}

func TestUseCaseExecuteFollowsTheSchema(t *testing.T) {
	schema := compileSchema(t)
	tests := []struct {
		name    string
		cfg     config.Configuration
		plugins []pluginSentence
	}{
		{name: "gitlab with its own CI and plugins", cfg: gitlab, plugins: pluginSentences},
		{name: "argo", cfg: argo, plugins: pluginSentences[1:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newUseCase(t, tt.cfg, tt.plugins)
			got, err := uc.Execute(t.Context(), Request{})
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

// TestSchemaRefusesAnotherDocument checks the schema is not so loose it takes anything.
func TestSchemaRefusesAnotherDocument(t *testing.T) {
	schema := compileSchema(t)
	tests := []struct {
		name     string
		document string
	}{
		{name: "another kind", document: `{"apiVersion":"sauron.delfimarime.github.io/v1alpha1","kind":"Configuration","metadata":{"cli":{"version":"","hash":""},"repository":"","engine":""},"spec":{"types":[],"dynamicValues":[],"sentences":[]}}`},
		{name: "an unknown key", document: `{"apiVersion":"sauron.delfimarime.github.io/v1alpha1","kind":"Vocabulary","metadata":{"cli":{"version":"","hash":""},"repository":"","engine":""},"spec":{"types":[],"dynamicValues":[],"sentences":[]},"extra":1}`},
		{name: "a sentence without a keyword", document: `{"apiVersion":"sauron.delfimarime.github.io/v1alpha1","kind":"Vocabulary","metadata":{"cli":{"version":"","hash":""},"repository":"","engine":""},"spec":{"types":[],"dynamicValues":[],"sentences":[{"text":"a","description":"","example":"a","source":"core","parameters":[]}]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(tt.document))
			require.NoError(t, err)

			// Act
			err = schema.Validate(instance)

			// Assert
			assert.Error(t, err)
		})
	}
}

func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path, err := filepath.Abs(schemaPath)
	require.NoError(t, err)
	schema, err := jsonschema.NewCompiler().Compile(path)
	require.NoError(t, err)
	return schema
}
