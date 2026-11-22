package usecase

import (
	"errors"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/delfimarime/sauron/cli/internal/integration"
	integrationmock "github.com/delfimarime/sauron/cli/internal/integration/mock"
	"github.com/delfimarime/sauron/cli/internal/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/service/mock"
)

// passing is a catalog that takes every step.
func passing() *integrationmock.MockBasedCatalog {
	catalog := &integrationmock.MockBasedCatalog{}
	catalog.On("Check", mock.Anything).Return(nil)
	return catalog
}

// assertValidateResult checks a result against want; an expected feature error is
// matched by the text it contains.
func assertValidateResult(t *testing.T, want, got *ValidateResult) {
	t.Helper()
	require.Len(t, got.Features, len(want.Features))
	for i, feature := range want.Features {
		assert.Equal(t, feature.Source, got.Features[i].Source)
		assert.Equal(t, feature.Scenarios, got.Features[i].Scenarios)
		if feature.Err == nil {
			assert.NoError(t, got.Features[i].Err)
			continue
		}
		assert.ErrorContains(t, got.Features[i].Err, feature.Err.Error())
	}
}

func TestValidateUseCaseExecute(t *testing.T) {
	errDiscover := errors.New("discovery: absent")
	fs := afero.NewMemMapFs()
	for path, content := range map[string]string{
		"smoke/ok.feature":     "Feature: x\n  Scenario: y\n    Given a\n",
		"smoke/broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	} {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	ok := service.Source{Path: "smoke/ok.feature", Book: "smoke"}
	broken := service.Source{Path: "smoke/broken.feature", Book: "smoke"}
	tests := []struct {
		name    string
		sources []service.Source
		err     error
		want    *ValidateResult
		wantErr error
	}{
		{
			name:    "reports every feature file",
			sources: []service.Source{broken, ok},
			want: &ValidateResult{Features: []ValidateFeatureReport{
				{Source: broken, Err: errors.New("parser: smoke/broken.feature")},
				{Source: ok, Scenarios: 1},
			}},
		},
		{name: "returns the discovery's error", err: errDiscover, wantErr: errDiscover},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "smoke").Return(tt.sources, tt.err).Once()

			// Act
			got, err := NewValidateUseCase(service.NewParser(fs, noop.NewTracerProvider().Tracer("")), discovery, passing()).Execute(t.Context(), ValidateRequest{Path: "smoke"})

			// Assert
			discovery.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assertValidateResult(t, tt.want, got)
		})
	}
}

func TestValidateUseCaseExecuteChecksGitEngineSentences(t *testing.T) {
	fs := afero.NewMemMapFs()
	content := "Feature: x\n" +
		"  Scenario: merge request\n" +
		"    Given the project \"group/x\"\n" +
		"    When the workflow is started on the merge request\n" +
		"    Then a workflow should be triggered\n" +
		"    And no workflow should be triggered\n"
	require.NoError(t, afero.WriteFile(fs, "git.feature", []byte(content), 0o600))
	src := service.Source{Path: "git.feature"}
	gitOnly := []string{"the workflow is started on the merge request", "a workflow should be triggered", "no workflow should be triggered"}
	tests := []struct {
		name    string
		setup   func(*integrationmock.MockBasedCatalog)
		wantErr []string
	}{
		{
			name:  "the engine carries them out",
			setup: func(c *integrationmock.MockBasedCatalog) { c.On("Check", mock.Anything).Return(nil).Times(4) },
		},
		{
			name: "an engine that does not reports each one",
			setup: func(c *integrationmock.MockBasedCatalog) {
				c.On("Check", `the project "group/x"`).Return(nil).Once()
				for _, text := range gitOnly {
					c.On("Check", text).Return(integration.ErrNotGitEngine).Once()
				}
			},
			wantErr: []string{
				`validate: line 2: scenario "merge request": "the workflow is started on the merge request": integration: the sentence needs`,
				`validate: line 2: scenario "merge request": "a workflow should be triggered"`,
				`validate: line 2: scenario "merge request": "no workflow should be triggered"`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "git.feature").Return([]service.Source{src}, nil).Once()
			catalog := &integrationmock.MockBasedCatalog{}
			tt.setup(catalog)

			// Act
			got, err := NewValidateUseCase(service.NewParser(fs, noop.NewTracerProvider().Tracer("")), discovery, catalog).Execute(t.Context(), ValidateRequest{Path: "git.feature"})

			// Assert
			require.NoError(t, err)
			catalog.AssertExpectations(t)
			require.Len(t, got.Features, 1)
			feature := got.Features[0]
			assert.Equal(t, 1, feature.Scenarios)
			if tt.wantErr == nil {
				assert.NoError(t, feature.Err)
				return
			}
			assert.ErrorIs(t, feature.Err, integration.ErrNotGitEngine)
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, feature.Err, want)
			}
		})
	}
}

func TestValidateUseCaseExecuteChecksValues(t *testing.T) {
	errRefused := errors.New(`{replicas} "9": greater than 5`)
	fs := afero.NewMemMapFs()
	content := "Feature: x\n" +
		"  Scenario: deploy\n" +
		"    Given the project \"group/x\"\n" +
		"    Then \"api\" is deployed to prod with 9 replicas\n"
	require.NoError(t, afero.WriteFile(fs, "deploy.feature", []byte(content), 0o600))
	src := service.Source{Path: "deploy.feature"}
	tests := []struct {
		name    string
		setup   func(*integrationmock.MockBasedCatalog)
		wantErr string
	}{
		{
			name: "every value the plugins' types take",
			setup: func(catalog *integrationmock.MockBasedCatalog) {
				catalog.On("Check", mock.Anything).Return(nil).Twice()
			},
		},
		{
			name: "a value a plugin's type refuses, at its scenario",
			setup: func(catalog *integrationmock.MockBasedCatalog) {
				catalog.On("Check", `the project "group/x"`).Return(nil).Once()
				catalog.On("Check", `"api" is deployed to prod with 9 replicas`).Return(errRefused).Once()
			},
			wantErr: `validate: line 2: scenario "deploy": "\"api\" is deployed to prod with 9 replicas": {replicas} "9": greater than 5`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "deploy.feature").Return([]service.Source{src}, nil).Once()
			catalog := &integrationmock.MockBasedCatalog{}
			tt.setup(catalog)

			// Act
			got, err := NewValidateUseCase(service.NewParser(fs, noop.NewTracerProvider().Tracer("")), discovery, catalog).Execute(t.Context(), ValidateRequest{Path: "deploy.feature"})

			// Assert
			require.NoError(t, err)
			catalog.AssertExpectations(t)
			require.Len(t, got.Features, 1)
			feature := got.Features[0]
			if tt.wantErr == "" {
				assert.NoError(t, feature.Err)
				return
			}
			assert.ErrorIs(t, feature.Err, errRefused)
			assert.EqualError(t, feature.Err, tt.wantErr)
		})
	}
}
