package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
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

// A source over dir/features read as project.
func featuresSource(t *testing.T, dir string, project model.Project) *service.ProjectSource {
	t.Helper()
	root, err := os.OpenRoot(filepath.Join(dir, "features"))
	require.NoError(t, err)
	src := service.NewProjectSource(project, root, nil)
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func TestListProjectParametersUseCase(t *testing.T) {
	text := ParameterSchema{Type: config.TypeString}
	replicas := config.Type{Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0), Description: "Replicas."}
	secretEnv := map[string]config.Parameter{"env": {
		Type:    config.Type{Type: config.TypeString, Enum: []any{"dev", "s3cret"}, Pattern: "^(dev|s3cret)$", Description: "Not s3cret.", Examples: []any{"s3cret"}},
		Default: "s3cret",
	}}
	oneEnv := map[string]string{"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }}\n"}
	tests := []struct {
		name     string
		files    map[string]string
		project  model.Project
		scenario []string
		unmasked bool
		page     appusecase.PageRequest
		want     *ListProjectParametersResult
	}{
		{
			name:  "outline rows, doc strings and tables, a scenario counted once per name",
			files: map[string]string{"features/release.feature": parametersFeature},
			want: parametersPage([]ProjectParameter{
				{Name: "branch", NumberOfScenarios: 1, Schema: text},
				{Name: "dev", NumberOfScenarios: 2, Schema: text},
				{Name: "prod", NumberOfScenarios: 1, Schema: text},
				{Name: "token", NumberOfScenarios: 1, Schema: text},
				{Name: "version", NumberOfScenarios: 4, Schema: text},
			}, 5),
		},
		{
			name:     "only the selected scenarios' parameters",
			files:    map[string]string{"features/release.feature": parametersFeature, "features/other.feature": "Feature: O\n  Scenario: S\n    Given {{ .Parameters.other }}\n"},
			scenario: []string{"release.feature:A table", "release.feature:Deploy prod"},
			want: parametersPage([]ProjectParameter{
				{Name: "branch", NumberOfScenarios: 1, Schema: text},
				{Name: "prod", NumberOfScenarios: 1, Schema: text},
				{Name: "version", NumberOfScenarios: 1, Schema: text},
			}, 3),
		},
		{
			name: "a file or a template that does not parse is skipped",
			files: map[string]string{
				"features/a.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }} and {{ .Parameters.x\n",
				"features/b.feature": "Feature: B\n  Scenario: S\n    Given {{ .Parameters.env }}\n",
				"features/c.feature": "not gherkin {{ .Parameters.secret }}",
			},
			want: parametersPage([]ProjectParameter{{Name: "env", NumberOfScenarios: 1, Schema: text}}, 1),
		},
		{
			name:  "a project with no feature file",
			files: map[string]string{"features/notes.txt": "{{ .Parameters.x }}"},
			want:  parametersPage([]ProjectParameter{}, 0),
		},
		{
			name:  "as the index declares them, with the values file's value, those no scenario uses left out",
			files: map[string]string{"features/release.feature": parametersFeature},
			project: model.Project{
				Parameters: map[string]config.Parameter{
					"version": {Type: config.Type{Type: config.TypeString, Pattern: "^[0-9.]+$", Description: "The version to release.", Examples: []any{"1.2"}}, Default: "1.0"},
					"dev":     {Type: replicas, Default: 2.0},
					"prod":    {Type: config.Type{Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0), Description: "Replicas in production."}},
					"unused":  {Type: config.Type{Type: config.TypeBoolean}},
				},
				Values: map[string]string{"version": "1.4", "unused": "true"},
			},
			want: parametersPage([]ProjectParameter{
				{Name: "branch", NumberOfScenarios: 1, Schema: text},
				{Name: "dev", NumberOfScenarios: 2, Schema: ParameterSchema{Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0)}, Default: new("2"), Description: "Replicas."},
				{Name: "prod", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0)}, Description: "Replicas in production."},
				{Name: "token", NumberOfScenarios: 1, Schema: text},
				{Name: "version", NumberOfScenarios: 4, Schema: ParameterSchema{Type: config.TypeString, Pattern: "^[0-9.]+$"}, Default: new("1.0"), Value: new("1.4"), Description: "The version to release.", Examples: []string{"1.2"}},
			}, 5),
		},
		{
			name:    "the index's and the values file's texts masked",
			files:   oneEnv,
			project: model.Project{Parameters: secretEnv, Values: map[string]string{"env": "s3cret"}},
			want: parametersPage([]ProjectParameter{{
				Name: "env", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "***"}, Pattern: "^(dev|***)$"},
				Default: new("***"), Value: new("***"), Description: "Not ***.", Examples: []string{"***"},
			}}, 1),
		},
		{
			name:     "unmasked for a run's checks",
			files:    oneEnv,
			project:  model.Project{Parameters: secretEnv, Values: map[string]string{"env": "s3cret"}},
			unmasked: true,
			want: parametersPage([]ProjectParameter{{
				Name: "env", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "s3cret"}, Pattern: "^(dev|s3cret)$"},
				Default: new("s3cret"), Value: new("s3cret"), Description: "Not s3cret.", Examples: []string{"s3cret"},
			}}, 1),
		},
		{
			name:    "numbers in plain decimal",
			files:   map[string]string{"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.n }}\n"},
			project: model.Project{Parameters: map[string]config.Parameter{"n": {Type: config.Type{Type: config.TypeNumber, Examples: []any{0.00001}}, Default: 1000000.0}}},
			want: parametersPage([]ProjectParameter{{
				Name: "n", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeNumber}, Default: new("1000000"), Examples: []string{"0.00001"},
			}}, 1),
		},
		{
			name:  "the index's custom types, by name, whether a parameter uses them or not",
			files: oneEnv,
			project: model.Project{Types: map[string]config.Type{
				"stage":   {Type: config.TypeString, Enum: []any{"dev", "prod"}, Description: "A stage.", Examples: []any{"dev"}},
				"version": {Type: config.TypeString, Pattern: "^[0-9.]+$"},
			}},
			want: parametersPage([]ProjectParameter{{Name: "env", NumberOfScenarios: 1, Schema: text}}, 1,
				ProjectType{Name: "stage", Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "prod"}}, Description: "A stage.", Examples: []string{"dev"}},
				ProjectType{Name: "version", Schema: ParameterSchema{Type: config.TypeString, Pattern: "^[0-9.]+$"}},
			),
		},
		{
			name:    "the custom types' texts masked",
			files:   oneEnv,
			project: model.Project{Types: map[string]config.Type{"env": secretEnv["env"].Type}},
			want: parametersPage([]ProjectParameter{{Name: "env", NumberOfScenarios: 1, Schema: text}}, 1,
				ProjectType{Name: "env", Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "***"}, Pattern: "^(dev|***)$"}, Description: "Not ***.", Examples: []string{"***"}},
			),
		},
		{
			name:  "a page",
			files: map[string]string{"features/release.feature": parametersFeature},
			page:  appusecase.PageRequest{Offset: 1, Limit: 1},
			want:  parametersPage([]ProjectParameter{{Name: "dev", NumberOfScenarios: 2, Schema: text}}, 5),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)
			discovery, parser := featureServices(t)
			mask := config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "s3cret"}})
			uc := newListProjectParametersUseCase(listProjectParametersUseCaseParams{Parser: parser, Discovery: discovery, Mask: mask})
			req := ListProjectParametersRequest{Source: featuresSource(t, dir, tt.project), Scenario: tt.scenario, PageRequest: tt.page, unmasked: tt.unmasked}

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func parametersPage(items []ProjectParameter, total int, types ...ProjectType) *ListProjectParametersResult {
	return &ListProjectParametersResult{Page: appusecase.Page[ProjectParameter]{Items: items, Total: total}, Types: types}
}

func TestListProjectParametersUseCaseOpensTheAPIsProject(t *testing.T) {
	tests := []struct {
		name     string
		open     error
		scenario []string
		wantKind appusecase.ErrorKind
		wantCode string
	}{
		{name: "opened at the commit, then closed"},
		{name: "a project home does not hold", open: service.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound},
		{name: "a moved clone", open: service.ErrCommitChanged, wantKind: appusecase.ErrorKindConflict, wantCode: appusecase.CodeCommitChanged},
		{name: "a refused selection", scenario: []string{"a/b.feature"}, wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"features/release.feature": "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }}\n"})
			src := featuresSource(t, dir, model.Project{Name: "features"})
			resolver := &servicemock.MockBasedProjectResolver{}
			if tt.open != nil {
				resolver.On("Open", mock.Anything, "features", testCommit).Return(nil, tt.open).Once()
			} else {
				resolver.On("Open", mock.Anything, "features", testCommit).Return(src, nil).Once()
			}
			discovery, parser := featureServices(t)
			uc := newListProjectParametersUseCase(listProjectParametersUseCaseParams{Parser: parser, Discovery: discovery, Mask: &config.SecretMask{}, Resolver: resolver})

			// Act
			got, err := uc.Execute(t.Context(), ListProjectParametersRequest{Project: "features", Commit: testCommit, Scenario: tt.scenario})

			// Assert
			resolver.AssertExpectations(t)
			if tt.wantCode != "" {
				assert.Nil(t, got)
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantCode, refused.Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []ProjectParameter{{Name: "env", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString}}}, got.Items)
			assert.True(t, closedSource(src))
		})
	}
}
