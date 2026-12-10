package usecase

import (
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

func TestListPresetScenariosUseCase(t *testing.T) {
	files := map[string]string{
		"features/b.feature": "@sauron_preset_staging\nFeature: B\n  Scenario: S\n    Given a step\n" +
			"  @sauron_preset_prod\n  Scenario: T\n    Given a step\n",
		"features/a.feature": "Feature: A\n  Scenario: None\n    Given a step\n  @sauron_preset_staging\n  Scenario Outline: Row <v>\n    Given <v>\n" +
			"    Examples:\n      | v |\n      | 1 |\n      | 2 |\n  @sauron_preset_gone\n  Scenario: Gone\n    Given a step\n",
		"features/c.feature": "not gherkin",
	}
	tests := []struct {
		name      string
		preset    string
		page      appusecase.PageRequest
		want      []PresetScenario
		wantTotal int
		wantKind  appusecase.ErrorKind
	}{
		{
			name: "each scenario whose nearest tag names it, an outline's rows each, by file then line", preset: "staging",
			want: []PresetScenario{
				{Path: "a.feature", Name: "Row 1", Line: 9}, {Path: "a.feature", Name: "Row 2", Line: 10}, {Path: "b.feature", Name: "S", Line: 3},
			},
			wantTotal: 3,
		},
		{
			name: "a page", preset: "staging", page: appusecase.PageRequest{Offset: 1, Limit: 1},
			want: []PresetScenario{{Path: "a.feature", Name: "Row 2", Line: 10}}, wantTotal: 3,
		},
		{name: "a preset no scenario names", preset: "unused", want: []PresetScenario{}},
		{name: "a preset with no file", preset: "gone", wantKind: appusecase.ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, files)
			discovery, parser := featureServices(t)
			src := featuresSource(t, dir, model.Project{Name: "features", Presets: testPresets})
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "features", "abc").Return(src, nil).Once()
			uc := newListPresetScenariosUseCase(listPresetScenariosUseCaseParams{Parser: parser, Discovery: discovery, Mask: new(config.SecretMask), Resolver: resolver})

			// Act
			got, err := uc.Execute(t.Context(), ListPresetScenariosRequest{Project: "features", Commit: "abc", Preset: tt.preset, PageRequest: tt.page})

			// Assert
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
			if tt.wantKind != 0 {
				requireRefusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Items)
			assert.Equal(t, tt.wantTotal, got.Total)
		})
	}
}

func TestListPresetScenariosUseCaseOfNoSuchProject(t *testing.T) {
	// Arrange
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "nope", "").Return(nil, service.ErrProjectNotFound).Once()
	discovery, parser := featureServices(t)
	uc := newListPresetScenariosUseCase(listPresetScenariosUseCaseParams{Parser: parser, Discovery: discovery, Mask: new(config.SecretMask), Resolver: resolver})

	// Act
	_, err := uc.Execute(t.Context(), ListPresetScenariosRequest{Project: "nope", Preset: "staging"})

	// Assert
	requireRefusal(t, err, appusecase.ErrorKindNotFound)
}
