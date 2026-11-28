package usecase

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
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

func TestValidateUseCaseExecute(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"smoke/ok.feature":       "Feature: x\n  Scenario: y\n    Given a\n",
		"smoke/conflict.feature": "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: y\n    Given a\n",
		"smoke/broken.feature":   "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	})
	ok := service.Source{Path: filepath.Join(dir, "smoke", "ok.feature"), Collection: "smoke"}
	broken := service.Source{Path: filepath.Join(dir, "smoke", "broken.feature"), Collection: "smoke"}
	conflict := service.Source{Path: filepath.Join(dir, "smoke", "conflict.feature"), Collection: "smoke"}
	tests := []struct {
		name    string
		sources []service.Source
		err     error
		want    []ValidateFeatureReport
		wantMsg []string
		wantErr error
	}{
		{
			name:    "reports every feature file",
			sources: []service.Source{broken, ok},
			want:    []ValidateFeatureReport{{Source: broken}, {Source: ok, Scenarios: 1}},
			wantMsg: []string{"parser: " + broken.Path, ""},
		},
		{
			name:    "reports a group conflict on its file only",
			sources: []service.Source{conflict, ok},
			want:    []ValidateFeatureReport{{Source: conflict, Scenarios: 1}, {Source: ok, Scenarios: 1}},
			wantMsg: []string{"@sauron_group_a and @sauron_group_b", ""},
		},
		{name: "returns the discovery's error", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "smoke").Return(tt.sources, tt.err).Once()

			// Act
			got, err := NewValidateUseCase(newParser(t), discovery, passing(), new(config.SecretMask)).Execute(t.Context(), ValidateRequest{Path: "smoke"})

			// Assert
			discovery.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Features, len(tt.want))
			for i, want := range tt.want {
				assert.Equal(t, want.Source, got.Features[i].Source)
				assert.Equal(t, want.Scenarios, got.Features[i].Scenarios)
				if tt.wantMsg[i] == "" {
					assert.NoError(t, got.Features[i].Err)
				} else {
					assert.ErrorContains(t, got.Features[i].Err, tt.wantMsg[i])
				}
			}
		})
	}
}

func TestValidateUseCaseExecuteChecksGitEngineSentences(t *testing.T) {
	content := "Feature: x\n" +
		"  Scenario: merge request\n" +
		"    Given the project \"group/x\"\n" +
		"    When the workflow is started on the merge request\n" +
		"    Then a workflow should be triggered\n" +
		"    And no workflow should be triggered\n"
	src := service.Source{Path: filepath.Join(writeFiles(t, map[string]string{"git.feature": content}), "git.feature")}
	gitOnly := []string{"the workflow is started on the merge request", "a workflow should be triggered", "no workflow should be triggered"}
	tests := []struct {
		name    string
		setup   func(*integrationmock.MockBasedCatalog)
		wantMsg []string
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
			wantMsg: []string{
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
			got, err := NewValidateUseCase(newParser(t), discovery, catalog, new(config.SecretMask)).Execute(t.Context(), ValidateRequest{Path: "git.feature"})

			// Assert
			require.NoError(t, err)
			catalog.AssertExpectations(t)
			require.Len(t, got.Features, 1)
			feature := got.Features[0]
			assert.Equal(t, 1, feature.Scenarios)
			if tt.wantMsg == nil {
				assert.NoError(t, feature.Err)
				return
			}
			assert.ErrorIs(t, feature.Err, integration.ErrNotGitEngine)
			for _, want := range tt.wantMsg {
				assert.ErrorContains(t, feature.Err, want)
			}
		})
	}
}

func TestValidateUseCaseExecuteChecksValues(t *testing.T) {
	errRefused := errors.New(`{replicas} "9": greater than 5`)
	content := "Feature: x\n" +
		"  Scenario: deploy\n" +
		"    Given the project \"group/x\"\n" +
		"    Then \"api\" is deployed to prod with 9 replicas\n"
	src := service.Source{Path: filepath.Join(writeFiles(t, map[string]string{"deploy.feature": content}), "deploy.feature")}
	tests := []struct {
		name    string
		setup   func(*integrationmock.MockBasedCatalog)
		wantMsg string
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
			wantMsg: `validate: line 2: scenario "deploy": "\"api\" is deployed to prod with 9 replicas": {replicas} "9": greater than 5`,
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
			got, err := NewValidateUseCase(newParser(t), discovery, catalog, new(config.SecretMask)).Execute(t.Context(), ValidateRequest{Path: "deploy.feature"})

			// Assert
			require.NoError(t, err)
			catalog.AssertExpectations(t)
			require.Len(t, got.Features, 1)
			feature := got.Features[0]
			if tt.wantMsg == "" {
				assert.NoError(t, feature.Err)
				return
			}
			assert.ErrorIs(t, feature.Err, errRefused)
			assert.EqualError(t, feature.Err, tt.wantMsg)
		})
	}
}

// TestValidateUseCaseExecuteMasksErrors proves validate prints no secret: each file's path and
// error go through the graph's mask, with the configuration's credentials and the secrets added
// since.
func TestValidateUseCaseExecuteMasksErrors(t *testing.T) {
	// Arrange
	errRefused := errors.New("refused")
	content := "Feature: x\n  Scenario: login\n    Given the tokens \"glpat-repository\" and \"vault-secret\"\n"
	dir := writeFiles(t, map[string]string{"glpat-repository/login.feature": content})
	src := service.Source{Path: filepath.Join(dir, "glpat-repository", "login.feature"), Collection: "glpat-repository"}
	discovery := &servicemock.MockBasedDiscoveryService{}
	discovery.On("Discover", mock.Anything, "login.feature").Return([]service.Source{src}, nil).Once()
	catalog := &integrationmock.MockBasedCatalog{}
	catalog.On("Check", mock.Anything).Return(errRefused).Once()
	mask := config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "glpat-repository"}})
	uc := NewValidateUseCase(newParser(t), discovery, catalog, mask)
	mask.Add("vault-secret")

	// Act
	got, err := uc.Execute(t.Context(), ValidateRequest{Path: "login.feature"})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 1)
	assert.ErrorIs(t, got.Features[0].Err, errRefused)
	assert.EqualError(t, got.Features[0].Err, `validate: line 2: scenario "login": "the tokens \"***\" and \"***\"": refused`)
	assert.Equal(t, filepath.Join(dir, "***", "login.feature"), got.Features[0].Source.Path)
}

func TestValidateUseCaseGroupConflictMessage(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantMsg string
	}{
		{
			name:    "a scenario in two groups",
			content: "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: y\n    Given a\n",
			wantMsg: "group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name:    "a group name godog would read as a filter",
			content: "Feature: x\n  @sauron_group_deploy,prod\n  Scenario: y\n    Given a\n",
			wantMsg: "group: invalid name: a.feature:3: @sauron_group_deploy,prod: no ',', '~' or '&&'",
		},
		{
			name:    "a scenario in one group",
			content: "Feature: x\n  @sauron_group_deploy\n  Scenario: y\n    Given a\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": tt.content})
			src := service.Source{Path: filepath.Join(dir, "a.feature")}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "a.feature").Return([]service.Source{src}, nil).Once()

			// Act
			got, err := NewValidateUseCase(newParser(t), discovery, passing(), new(config.SecretMask)).Execute(t.Context(), ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			discovery.AssertExpectations(t)
			require.Len(t, got.Features, 1)
			report := got.Features[0]
			assert.Equal(t, 1, report.Scenarios)
			if tt.wantMsg == "" {
				assert.NoError(t, report.Err)
				return
			}
			require.Error(t, report.Err)
			assert.Equal(t, tt.wantMsg, strings.ReplaceAll(report.Err.Error(), dir+string(filepath.Separator), ""))
		})
	}
}

func TestValidateUseCaseGroupConflictKeepsStepErrors(t *testing.T) {
	errUnknown := errors.New("no such sentence")
	content := "@sauron_group_a\nFeature: x\n" +
		"  @sauron_group_b\n  Scenario: y\n    Given a known step\n    When an unknown step\n" +
		"  Scenario: z\n    Given a known step\n"
	tests := []struct {
		name          string
		setup         func(*integrationmock.MockBasedCatalog)
		wantScenarios int
		wantErr       error
		wantMsg       string
	}{
		{
			name: "the group error and the step error, in that order",
			setup: func(c *integrationmock.MockBasedCatalog) {
				c.On("Check", "a known step").Return(nil).Twice()
				c.On("Check", "an unknown step").Return(errUnknown).Once()
			},
			wantScenarios: 2,
			wantErr:       errUnknown,
			wantMsg: "group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b\n" +
				`validate: line 4: scenario "y": "an unknown step": no such sentence`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": content})
			src := service.Source{Path: filepath.Join(dir, "a.feature")}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "a.feature").Return([]service.Source{src}, nil).Once()
			catalog := &integrationmock.MockBasedCatalog{}
			tt.setup(catalog)

			// Act
			got, err := NewValidateUseCase(newParser(t), discovery, catalog, new(config.SecretMask)).Execute(t.Context(), ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			discovery.AssertExpectations(t)
			catalog.AssertExpectations(t)
			require.Len(t, got.Features, 1)
			report := got.Features[0]
			assert.Equal(t, tt.wantScenarios, report.Scenarios)
			require.ErrorIs(t, report.Err, tt.wantErr)
			assert.Equal(t, tt.wantMsg, strings.ReplaceAll(report.Err.Error(), dir+string(filepath.Separator), ""))
		})
	}
}

func TestValidateResultValid(t *testing.T) {
	valid := ValidateFeatureReport{Scenarios: 1}
	invalid := ValidateFeatureReport{Err: errBoom}
	tests := []struct {
		name   string
		result *ValidateResult
		want   bool
	}{
		{name: "no feature file", result: &ValidateResult{}, want: true},
		{name: "every feature file valid", result: &ValidateResult{Features: []ValidateFeatureReport{valid, valid}}, want: true},
		{name: "one invalid feature file makes the result invalid", result: &ValidateResult{Features: []ValidateFeatureReport{valid, invalid}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Valid()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
