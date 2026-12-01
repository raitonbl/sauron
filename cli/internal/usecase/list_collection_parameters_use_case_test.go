package usecase

import (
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
				{Name: "branch", NumberOfScenarios: 1},
				{Name: "dev", NumberOfScenarios: 2},
				{Name: "prod", NumberOfScenarios: 1},
				{Name: "token", NumberOfScenarios: 1},
				{Name: "version", NumberOfScenarios: 4},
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
			want: &ListCollectionParametersResult{Items: []CollectionParameter{{Name: "env", NumberOfScenarios: 1}}, Total: 1},
		},
		{
			name:  "a collection with no feature file",
			files: map[string]string{"features/notes.txt": "{{ .Parameters.x }}"},
			req:   ListCollectionParametersRequest{Collection: "features"},
			want:  &ListCollectionParametersResult{Items: []CollectionParameter{}},
		},
		{
			name:  "a page",
			files: map[string]string{"features/release.feature": parametersFeature},
			req:   ListCollectionParametersRequest{Collection: "features", PageRequest: PageRequest{Offset: 1, Limit: 1}},
			want:  &ListCollectionParametersResult{Items: []CollectionParameter{{Name: "dev", NumberOfScenarios: 2}}, Total: 5},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)
			discovery, parser := featureServices(t)
			uc := newListCollectionParametersUseCase(parser, discovery, config.Configuration{Web: config.Web{WorkDirectory: dir}})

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
	uc := newListCollectionParametersUseCase(parser, discovery, config.Configuration{Web: config.Web{WorkDirectory: t.TempDir()}})

	// Act
	got, err := uc.Execute(t.Context(), ListCollectionParametersRequest{Collection: "missing"})

	// Assert
	assert.Nil(t, got)
	refused := requireRefusal(t, err, ErrorKindNotFound)
	assert.Equal(t, CodeNotFound, refused.Code)
}
