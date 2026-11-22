package validate

import (
	"errors"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/hecate/cli/internal/engine/orchestrator/mock"
	"github.com/delfimarime/hecate/cli/internal/integration"
	pluginmock "github.com/delfimarime/hecate/cli/internal/integration/plugin/mock"
)

// passing is a registry whose plugins' types take every value.
func passing() *pluginmock.MockBasedRegistry {
	plugins := &pluginmock.MockBasedRegistry{}
	plugins.On("Check", mock.Anything).Return(nil)
	return plugins
}

// assertUnitReport checks a unit's report against want; an expected feature error is
// matched by the text it contains.
func assertUnitReport(t *testing.T, want, got UnitReport) {
	t.Helper()
	assert.Equal(t, want.Unit, got.Unit)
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

func TestUseCaseExecute(t *testing.T) {
	errDiscover := errors.New("orchestrator: absent")
	fs := afero.NewMemMapFs()
	for path, content := range map[string]string{
		"smoke/ok.feature":         "Feature: x\n  Scenario: y\n    Given a\n",
		"smoke/ch1/broken.gherkin": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	} {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	ok := language.Source{Path: "smoke/ok.feature", Book: "smoke", Rel: "ok.feature"}
	broken := language.Source{Path: "smoke/ch1/broken.gherkin", Book: "smoke", Rel: "ch1/broken.gherkin"}
	book := orchestrator.Unit{Book: "smoke", Path: "smoke", Sources: []language.Source{broken, ok}}
	tests := []struct {
		name    string
		units   []orchestrator.Unit
		err     error
		want    *Result
		wantErr error
	}{
		{
			name:  "reports every feature of every unit",
			units: []orchestrator.Unit{book},
			want: &Result{Units: []UnitReport{{Unit: book, Features: []FeatureReport{
				{Source: broken, Err: errors.New("language: smoke/ch1/broken.gherkin")},
				{Source: ok, Scenarios: 1},
			}}}},
		},
		{name: "returns the discovery's error", err: errDiscover, wantErr: errDiscover},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			paths := []string{"smoke"}
			discovery := &orchestratormock.MockBasedDiscovery{}
			discovery.On("Discover", mock.Anything, paths).Return(tt.units, tt.err).Once()

			// Act
			got, err := NewUseCase(language.NewParser(fs, noop.NewTracerProvider()), discovery, config.Configuration{}, passing()).Execute(t.Context(), Request{Paths: paths})

			// Assert
			discovery.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Units, len(tt.want.Units))
			for i, unit := range tt.want.Units {
				assertUnitReport(t, unit, got.Units[i])
			}
		})
	}
}

func TestUseCaseExecuteChecksGitOnlySentences(t *testing.T) {
	fs := afero.NewMemMapFs()
	content := "Feature: x\n" +
		"  Scenario: merge request\n" +
		"    Given the project \"group/x\"\n" +
		"    When the workflow is started on the merge request\n" +
		"    Then a workflow should be triggered\n" +
		"    And no workflow should be triggered\n"
	require.NoError(t, afero.WriteFile(fs, "git.feature", []byte(content), 0o600))
	src := language.Source{Path: "git.feature", Rel: "git.feature"}
	unit := orchestrator.Unit{Path: "git.feature", Sources: []language.Source{src}}
	tests := []struct {
		name    string
		cfg     config.Configuration
		wantErr []string
	}{
		{
			name: "the repository's CI carries them out",
			cfg:  config.Configuration{Engines: map[string]config.Engine{"ci": {Ref: config.RefRepository}}, EngineName: "ci"},
		},
		{
			name: "Argo Workflows reports each one",
			cfg:  config.Configuration{Engines: map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows}}, EngineName: "argo"},
			wantErr: []string{
				`validate: line 2: scenario "merge request": "the workflow is started on the merge request": integration: the sentence needs`,
				`validate: line 2: scenario "merge request": "a workflow should be triggered"`,
				`validate: line 2: scenario "merge request": "no workflow should be triggered"`,
			},
		},
		{name: "no engine selected skips the check", cfg: config.Configuration{Engines: map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery := &orchestratormock.MockBasedDiscovery{}
			discovery.On("Discover", mock.Anything, []string{"git.feature"}).Return([]orchestrator.Unit{unit}, nil).Once()

			// Act
			got, err := NewUseCase(language.NewParser(fs, noop.NewTracerProvider()), discovery, tt.cfg, passing()).Execute(t.Context(), Request{Paths: []string{"git.feature"}})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Units, 1)
			require.Len(t, got.Units[0].Features, 1)
			feature := got.Units[0].Features[0]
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

func TestUseCaseExecuteChecksCustomValues(t *testing.T) {
	errRefused := errors.New(`{replicas} "9": greater than 5`)
	fs := afero.NewMemMapFs()
	content := "Feature: x\n" +
		"  Scenario: deploy\n" +
		"    Given the project \"group/x\"\n" +
		"    Then \"api\" is deployed to prod with 9 replicas\n"
	require.NoError(t, afero.WriteFile(fs, "deploy.feature", []byte(content), 0o600))
	src := language.Source{Path: "deploy.feature", Rel: "deploy.feature"}
	unit := orchestrator.Unit{Path: "deploy.feature", Sources: []language.Source{src}}
	tests := []struct {
		name    string
		setup   func(*pluginmock.MockBasedRegistry)
		wantErr string
	}{
		{
			name:  "every value the plugins' types take",
			setup: func(plugins *pluginmock.MockBasedRegistry) { plugins.On("Check", mock.Anything).Return(nil).Twice() },
		},
		{
			name: "a value a plugin's type refuses, at its scenario",
			setup: func(plugins *pluginmock.MockBasedRegistry) {
				plugins.On("Check", `the project "group/x"`).Return(nil).Once()
				plugins.On("Check", `"api" is deployed to prod with 9 replicas`).Return(errRefused).Once()
			},
			wantErr: `validate: line 2: scenario "deploy": "\"api\" is deployed to prod with 9 replicas": {replicas} "9": greater than 5`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery := &orchestratormock.MockBasedDiscovery{}
			discovery.On("Discover", mock.Anything, []string{"deploy.feature"}).Return([]orchestrator.Unit{unit}, nil).Once()
			plugins := &pluginmock.MockBasedRegistry{}
			tt.setup(plugins)

			// Act
			got, err := NewUseCase(language.NewParser(fs, noop.NewTracerProvider()), discovery, config.Configuration{}, plugins).Execute(t.Context(), Request{Paths: []string{"deploy.feature"}})

			// Assert
			require.NoError(t, err)
			plugins.AssertExpectations(t)
			require.Len(t, got.Units, 1)
			require.Len(t, got.Units[0].Features, 1)
			feature := got.Units[0].Features[0]
			if tt.wantErr == "" {
				assert.NoError(t, feature.Err)
				return
			}
			assert.ErrorIs(t, feature.Err, errRefused)
			assert.EqualError(t, feature.Err, tt.wantErr)
		})
	}
}
