package usecase

import (
	"errors"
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

const presetsFeature = "@sauron_preset_staging\nFeature: A\n  Scenario: S\n    Given a step\n" +
	"  @sauron_preset_prod\n  Scenario: T\n    Given a step\n  Scenario: U\n    Given a step\n"

var testPresets = map[string]model.Preset{
	"staging": {File: "staging.preset.yaml", Values: map[string]string{"url": "https://s3cret.example", "env": "staging", "repo": "{{ .HTTP.Servers.nexus.URL }}/repo"}},
	"broken":  {File: "broken.preset.yaml", Values: map[string]string{"branch": "{{ .Git.Branch }}"}},
	"prod":    {File: "prod.preset.json", Values: map[string]string{}},
	"unused":  {File: "unused.preset.yaml", Values: map[string]string{"env": "x"}},
}

func TestListProjectPresetsUseCase(t *testing.T) {
	tests := []struct {
		name     string
		scenario []string
		want     []ProjectPreset
		// The selected scenarios, those of no preset included.
		wantScenarios int
		wantField     string
	}{
		{
			name: "every preset that reads by name, its values filled and masked, with the scenarios that name it", wantScenarios: 3,
			want: []ProjectPreset{
				{Name: "prod", File: "prod.preset.json", Tag: "@sauron_preset_prod", NumberOfScenarios: 1, Parameters: []PresetParameter{}},
				{Name: "staging", File: "staging.preset.yaml", Tag: "@sauron_preset_staging", NumberOfScenarios: 2, Parameters: []PresetParameter{
					{Name: "env", Value: "staging", ResolvedValue: "staging"},
					{Name: "repo", Value: "{{ .HTTP.Servers.nexus.URL }}/repo", ResolvedValue: "https://nexus.local/repo"},
					{Name: "url", Value: "https://***.example", ResolvedValue: "https://***.example"},
				}},
				{Name: "unused", File: "unused.preset.yaml", Tag: "@sauron_preset_unused", Parameters: []PresetParameter{{Name: "env", Value: "x", ResolvedValue: "x"}}},
			},
		},
		{
			name: "only the selected scenarios are counted", scenario: []string{"a.feature:S"}, wantScenarios: 1,
			want: []ProjectPreset{
				{Name: "prod", File: "prod.preset.json", Tag: "@sauron_preset_prod", Parameters: []PresetParameter{}},
				{Name: "staging", File: "staging.preset.yaml", Tag: "@sauron_preset_staging", NumberOfScenarios: 1, Parameters: []PresetParameter{
					{Name: "env", Value: "staging", ResolvedValue: "staging"},
					{Name: "repo", Value: "{{ .HTTP.Servers.nexus.URL }}/repo", ResolvedValue: "https://nexus.local/repo"},
					{Name: "url", Value: "https://***.example", ResolvedValue: "https://***.example"},
				}},
				{Name: "unused", File: "unused.preset.yaml", Tag: "@sauron_preset_unused", Parameters: []PresetParameter{{Name: "env", Value: "x", ResolvedValue: "x"}}},
			},
		},
		{
			name: "a selection that does not parse", scenario: []string{"../a.feature"},
			wantField: "scenario",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"features/a.feature": presetsFeature})
			discovery, parser := featureServices(t)
			src := featuresSource(t, dir, model.Project{Name: "features", Presets: testPresets})
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "features", "abc").Return(src, nil).Once()
			mask := config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "s3cret"}})
			uc := newListProjectPresetsUseCase(listProjectPresetsUseCaseParams{Parser: parser, Discovery: discovery, Mask: mask, Resolver: resolver, Cfg: presetConfig})

			// Act
			got, err := uc.Execute(t.Context(), ListProjectPresetsRequest{Project: "features", Commit: "abc", Scenario: tt.scenario})

			// Assert
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
			if tt.wantField != "" {
				refused, ok := errors.AsType[*appusecase.Error](err)
				require.True(t, ok, "%v", err)
				require.Len(t, refused.Detail, 1)
				assert.Equal(t, tt.wantField, refused.Detail[0].Field)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Items)
			assert.Equal(t, len(tt.want), got.Total)
			assert.Equal(t, tt.wantScenarios, got.NumberOfScenarios)
		})
	}
}

func TestListProjectPresetsUseCaseOfNoSuchProject(t *testing.T) {
	// Arrange
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "nope", "").Return(nil, service.ErrProjectNotFound).Once()
	discovery, parser := featureServices(t)
	uc := newListProjectPresetsUseCase(listProjectPresetsUseCaseParams{Parser: parser, Discovery: discovery, Mask: new(config.SecretMask), Resolver: resolver})

	// Act
	_, err := uc.Execute(t.Context(), ListProjectPresetsRequest{Project: "nope"})

	// Assert
	refused, ok := errors.AsType[*appusecase.Error](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, appusecase.ErrorKindNotFound, refused.Kind)
}
