package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

const (
	createPresetBodyFixture = "project-preset-create.json"
	updatePresetBodyFixture = "project-preset-update.json"
)

func presetRouteCases(t *testing.T) []routeCase {
	t.Helper()
	staging := executionusecase.ProjectPreset{
		Name: "staging", File: "staging.preset.yaml", Tag: "@sauron_preset_staging", NumberOfScenarios: 14,
		Parameters: []executionusecase.PresetParameter{
			{Name: "environment", Value: "staging", ResolvedValue: "staging"},
			{Name: "repositoryUrl", Value: "{{ .HTTP.Servers.nexus.URL }}/repo", ResolvedValue: "https://nexus.example/repo"},
		},
	}
	production := executionusecase.ProjectPreset{
		Name: "production", File: "production.preset.json", Tag: "@sauron_preset_production", NumberOfScenarios: 8,
		Parameters: []executionusecase.PresetParameter{{Name: "environment", Value: "prod", ResolvedValue: "prod"}},
	}
	createBody := string(goldenFile(t, createPresetBodyFixture))
	createRequest := executionusecase.CreateProjectPresetRequest{
		Project: "features", Name: "staging", Values: map[string]string{"environment": "staging", "repositoryUrl": "{{ .HTTP.Servers.nexus.URL }}/repo"},
	}
	updateBody := string(goldenFile(t, updatePresetBodyFixture))
	updateRequest := executionusecase.UpdateProjectPresetRequest{
		Project: "features", Preset: "stage", Name: new("staging"), Values: map[string]string{"environment": "staging", "repositoryUrl": "{{ .HTTP.Servers.nexus.URL }}/repo"},
	}
	taken := sampleError(t, appusecase.CodePresetNameTaken, appusecase.ErrorKindConflict)
	return []routeCase{
		{
			name: "list the presets of the selected scenarios", method: http.MethodGet,
			target: BasePath + "/project/features/preset?commit=abc&scenario=deploy.feature&limit=2",
			arrange: func(m *fixtureMocks) {
				m.ListPresets.On("Execute", mock.Anything, executionusecase.ListProjectPresetsRequest{
					Project: "features", Commit: "abc", Scenario: []string{"deploy.feature"}, PageRequest: appusecase.PageRequest{Limit: 2},
				}).Return(&executionusecase.ListProjectPresetsResult{
					Page: appusecase.Page[executionusecase.ProjectPreset]{Items: []executionusecase.ProjectPreset{production, staging}, Total: 2}, NumberOfScenarios: 27,
				}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "2", "X-Result-Count": "2", "X-Scenario-Count": "27"},
			assertBody: goldenBody("project-preset-list.json"),
		},
		{
			name: "list the scenarios of a preset", method: http.MethodGet,
			target: BasePath + "/project/features/preset/staging/scenario?commit=abc&offset=1&limit=2",
			arrange: func(m *fixtureMocks) {
				m.PresetScenarios.On("Execute", mock.Anything, executionusecase.ListPresetScenariosRequest{
					Project: "features", Preset: "staging", Commit: "abc", PageRequest: appusecase.PageRequest{Offset: 1, Limit: 2},
				}).Return(&appusecase.Page[executionusecase.PresetScenario]{Items: []executionusecase.PresetScenario{
					{Path: "deploy.feature", Name: "Deploy to staging", Line: 12},
					{Path: "release/tag.feature", Name: "Tag a release", Line: 4},
				}, Total: 14}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "14", "X-Result-Count": "2"},
			assertBody: goldenBody("project-preset-scenario-list.json"),
		},
		{
			name: "list the scenarios of a preset that does not exist", method: http.MethodGet, target: BasePath + "/project/features/preset/missing/scenario",
			arrange: func(m *fixtureMocks) {
				m.PresetScenarios.On("Execute", mock.Anything, executionusecase.ListPresetScenariosRequest{Project: "features", Preset: "missing"}).
					Return(nil, sampleError(t, appusecase.CodeNotFound, appusecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: goldenBody("error/NOT_FOUND.json"),
		},
		{
			name: "create", method: http.MethodPost, target: BasePath + "/project/features/preset", body: createBody,
			arrange: func(m *fixtureMocks) {
				m.CreatePreset.On("Execute", mock.Anything, createRequest).Return(&staging, nil).Once()
			},
			wantStatus: http.StatusCreated, wantHeader: map[string]string{"Location": BasePath + "/project/features/preset/staging"},
			assertBody: goldenBody("project-preset.json"),
		},
		{
			name: "create with a name taken", method: http.MethodPost, target: BasePath + "/project/features/preset", body: createBody,
			arrange: func(m *fixtureMocks) {
				m.CreatePreset.On("Execute", mock.Anything, createRequest).Return(nil, taken).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/PRESET_NAME_TAKEN.json"),
		},
		{
			name: "rename and set the values", method: http.MethodPatch, target: BasePath + "/project/features/preset/stage", body: updateBody,
			arrange: func(m *fixtureMocks) {
				m.UpdatePreset.On("Execute", mock.Anything, updateRequest).Return(&staging, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("project-preset.json"),
		},
		{
			name: "rename only", method: http.MethodPatch, target: BasePath + "/project/features/preset/stage", body: `{"name":"staging"}`,
			arrange: func(m *fixtureMocks) {
				m.UpdatePreset.On("Execute", mock.Anything, executionusecase.UpdateProjectPresetRequest{Project: "features", Preset: "stage", Name: new("staging")}).
					Return(&staging, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("project-preset.json"),
		},
		{
			name: "remove", method: http.MethodDelete, target: BasePath + "/project/features/preset/staging",
			arrange: func(m *fixtureMocks) {
				m.RemovePreset.On("Execute", mock.Anything, executionusecase.RemoveProjectPresetRequest{Project: "features", Preset: "staging"}).
					Return(&executionusecase.RemoveProjectPresetResult{}, nil).Once()
			},
			wantStatus: http.StatusNoContent, assertBody: exactBody(nil),
		},
		{
			name: "remove a preset that does not exist", method: http.MethodDelete, target: BasePath + "/project/features/preset/missing",
			arrange: func(m *fixtureMocks) {
				m.RemovePreset.On("Execute", mock.Anything, executionusecase.RemoveProjectPresetRequest{Project: "features", Preset: "missing"}).
					Return(nil, sampleError(t, appusecase.CodeNotFound, appusecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: goldenBody("error/NOT_FOUND.json"),
		},
	}
}

func TestPresetController(t *testing.T) {
	runRoutes(t, presetRouteCases(t))
}
