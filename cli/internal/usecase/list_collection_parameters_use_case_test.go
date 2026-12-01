package usecase

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const parametersFeature = `Feature: Release

  Scenario Outline: Deploy <env>
    Given a pipeline for "{{ .Parameters.<param> | upper }}"
    Then the version is "{{ .Parameters.version }}"

    Examples:
      | env   | param  |
      | dev   | dev    |
      | prod  | prod   |
      | stage | dev    |

  Scenario: A doc string
    Given a pipeline with:
      """
      {{ .Parameters.token }} and {{ .Parameters.version }}
      """

  Scenario: A table
    Given a pipeline with:
      | key | value                    |
      | ref | {{ .Parameters.branch }} |

  Scenario: No parameter
    Given a pipeline for "{{ .Git.Branch }}"
`

func TestListCollectionParametersUseCase(t *testing.T) {
	text := ParameterSchema{Type: config.TypeString}
	tests := []struct {
		name  string
		files map[string]string
		req   ListCollectionParametersRequest
		want  *ListCollectionParametersResult
	}{
		{
			name:  "outline rows, doc strings and tables, a scenario counted once per name",
			files: map[string]string{"features/release.feature": parametersFeature},
			req:   ListCollectionParametersRequest{Collection: "features"},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{
				{Name: "branch", NumberOfScenarios: 1, Schema: text},
				{Name: "dev", NumberOfScenarios: 2, Schema: text},
				{Name: "prod", NumberOfScenarios: 1, Schema: text},
				{Name: "token", NumberOfScenarios: 1, Schema: text},
				{Name: "version", NumberOfScenarios: 4, Schema: text},
			}, Total: 5},
		},
		{
			name: "a file or a template that does not parse is skipped",
			files: map[string]string{
				"features/a.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }} and {{ .Parameters.x\n",
				"features/b.feature": "Feature: B\n  Scenario: S\n    Given {{ .Parameters.env }}\n",
				"features/c.feature": "not gherkin {{ .Parameters.secret }}",
			},
			req:  ListCollectionParametersRequest{Collection: "features"},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{{Name: "env", NumberOfScenarios: 1, Schema: text}}, Total: 1},
		},
		{
			name:  "a collection with no feature file",
			files: map[string]string{"features/notes.txt": "{{ .Parameters.x }}"},
			req:   ListCollectionParametersRequest{Collection: "features"},
			want:  &ListCollectionParametersResult{Items: []CollectionParameter{}},
		},
		{
			name: "as the parameters file declares them, those it declares and no scenario uses left out",
			files: map[string]string{
				"features/release.feature": parametersFeature,
				"features/parameters.yaml": `apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Parameters
spec:
  version: {type: string, pattern: "^[0-9.]+$", default: "1.0", description: The version to release., examples: ["1.2"]}
  dev: {$ref: replicas, default: 2}
  prod: {$ref: replicas, description: Replicas in production.}
  unused: {type: boolean}
`,
			},
			req: ListCollectionParametersRequest{Collection: "features"},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{
				{Name: "branch", NumberOfScenarios: 1, Schema: text},
				{Name: "dev", NumberOfScenarios: 2, Schema: ParameterSchema{Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0)}, Default: new("2"), Description: "Replicas."},
				{Name: "prod", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0)}, Description: "Replicas in production."},
				{Name: "token", NumberOfScenarios: 1, Schema: text},
				{Name: "version", NumberOfScenarios: 4, Schema: ParameterSchema{Type: config.TypeString, Pattern: "^[0-9.]+$"}, Default: new("1.0"), Description: "The version to release.", Examples: []string{"1.2"}},
			}, Total: 5},
		},
		{
			name: "the parameters file's texts masked",
			files: map[string]string{
				"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }}\n",
				"features/parameters.yaml": `apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Parameters
spec:
  env: {type: string, enum: [dev, s3cret], pattern: "^(dev|s3cret)$", default: s3cret, description: Not s3cret., examples: [s3cret]}
`,
			},
			req: ListCollectionParametersRequest{Collection: "features"},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{{
				Name: "env", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "***"}, Pattern: "^(dev|***)$"},
				Default: new("***"), Description: "Not ***.", Examples: []string{"***"},
			}}, Total: 1},
		},
		{
			name: "unmasked for a run's checks",
			files: map[string]string{
				"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }}\n",
				"features/parameters.yaml": `apiVersion: sauron.raitonbl.github.io/v1alpha1
kind: Parameters
spec:
  env: {type: string, enum: [dev, s3cret], pattern: "^(dev|s3cret)$", default: s3cret, description: Not s3cret., examples: [s3cret]}
`,
			},
			req: ListCollectionParametersRequest{Collection: "features", unmasked: true},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{{
				Name: "env", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "s3cret"}, Pattern: "^(dev|s3cret)$"},
				Default: new("s3cret"), Description: "Not s3cret.", Examples: []string{"s3cret"},
			}}, Total: 1},
		},
		{
			name: "JSON numbers in plain decimal",
			files: map[string]string{
				"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.n }}\n",
				"features/parameters.json": `{"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Parameters", "spec": {"n": {"type": "number", "default": 1000000, "examples": [0.00001]}}}`,
			},
			req: ListCollectionParametersRequest{Collection: "features"},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{{
				Name: "n", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeNumber}, Default: new("1000000"), Examples: []string{"0.00001"},
			}}, Total: 1},
		},
		{
			name: "a parameters file with problems declares nothing",
			files: map[string]string{
				"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }}\n",
				"features/parameters.json": `{"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Parameters", "spec": {"env": {"type": "integer", "default": "x"}}}`,
			},
			req:  ListCollectionParametersRequest{Collection: "features"},
			want: &ListCollectionParametersResult{Items: []CollectionParameter{{Name: "env", NumberOfScenarios: 1, Schema: text}}, Total: 1},
		},
		{
			name:  "a page",
			files: map[string]string{"features/release.feature": parametersFeature},
			req:   ListCollectionParametersRequest{Collection: "features", PageRequest: PageRequest{Offset: 1, Limit: 1}},
			want:  &ListCollectionParametersResult{Items: []CollectionParameter{{Name: "dev", NumberOfScenarios: 2, Schema: text}}, Total: 5},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)
			discovery, parser := featureServices(t)
			mask := config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "s3cret"}})
			types := map[string]config.Type{"replicas": {Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0), Description: "Replicas."}}
			uc := newListCollectionParametersUseCase(parser, discovery, mask, config.Configuration{Web: config.Web{WorkDirectory: dir}, Types: types})

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestListCollectionParametersUseCaseRefusesAnUnknownCollection(t *testing.T) {
	// Arrange
	discovery, parser := featureServices(t)
	uc := newListCollectionParametersUseCase(parser, discovery, &config.SecretMask{}, config.Configuration{Web: config.Web{WorkDirectory: t.TempDir()}})

	// Act
	got, err := uc.Execute(t.Context(), ListCollectionParametersRequest{Collection: "missing"})

	// Assert
	assert.Nil(t, got)
	refused := requireRefusal(t, err, ErrorKindNotFound)
	assert.Equal(t, CodeNotFound, refused.Code)
}

func TestListCollectionParametersUseCaseReadsAFolderByItsPath(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }}\n",
		"features/parameters.yaml": "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n  env: {type: string, default: dev}\n",
	})
	discovery, parser := featureServices(t)
	uc := newListCollectionParametersUseCase(parser, discovery, &config.SecretMask{}, config.Configuration{})

	// Act
	got, err := uc.Execute(t.Context(), ListCollectionParametersRequest{Path: filepath.Join(dir, "features")})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []CollectionParameter{{Name: "env", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString}, Default: new("dev")}}, got.Items)
}
