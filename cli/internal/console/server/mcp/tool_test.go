package mcp

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

const testID = "01JDZ8AAAAAAAAAAAAAAAAAAAA"

func TestTools(t *testing.T) {
	page := appusecase.PageRequest{Offset: 1, Limit: 2}
	project := &projectusecase.Project{Name: "checkout", Kind: "git", Path: "/home/projects/checkout", Tags: []string{}}
	const projectJSON = `{"kind":"git","name":"checkout","numberOfFeatures":0,"path":"/home/projects/checkout","tags":[]}`
	execution := &executionusecase.Execution{ID: testID, Name: "nightly", Project: "checkout", Scenario: []string{}, Tags: []string{}, State: "RUNNING"}
	const executionJSON = `{"creationDate":"0001-01-01T00:00:00Z","id":"` + testID + `","maximumConcurrency":0,"name":"nightly","path":"","project":"checkout",` +
		`"reportDirectory":"","scenario":[],"scenarioCount":{"CANCELLED":0,"ERRORED":0,"FAILED":0,"PASSED":0,"PENDING":0,"RUNNING":0,"SKIPPED":0},` +
		`"state":"RUNNING","tags":[]}`
	preset := executionusecase.ProjectPreset{
		Name: "staging", File: "staging.preset.yaml", Tag: "@sauron_preset_staging", NumberOfScenarios: 2,
		Parameters: []executionusecase.PresetParameter{{Name: "env", Value: "staging", ResolvedValue: "staging"}},
	}
	const presetJSON = `{"file":"staging.preset.yaml","name":"staging","numberOfScenarios":2,` +
		`"parameters":[{"name":"env","resolvedValue":"staging","value":"staging"}],"tag":"@sauron_preset_staging"}`
	tests := []struct {
		name  string
		tool  string
		args  map[string]any
		setup func(t *testing.T, in *serverParams)
		want  string
	}{
		{name: "get_info", tool: "get_info", setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Info, consoleusecase.GetInfoRequest{}, &consoleusecase.Info{Version: "1.0.0", Home: "/home", StartDate: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)}, nil)
		}, want: `{"engine":{},"home":"/home","maximumConcurrency":0,"repository":{},"startDate":"2026-12-21T10:00:00Z","version":"1.0.0"}`},
		{name: "get_vocabulary", tool: "get_vocabulary", setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Vocabulary, executionusecase.GetVocabularyRequest{}, &executionusecase.Vocabulary{Kind: "Vocabulary"}, nil)
		}, want: "{\n  \"apiVersion\": \"\",\n  \"kind\": \"Vocabulary\",\n  \"metadata\": {\n    \"cli\": {\n      \"version\": \"\",\n      \"hash\": \"\"\n    },\n" +
			"    \"repository\": \"\",\n    \"engine\": \"\"\n  },\n  \"spec\": {\n    \"types\": null,\n    \"dynamicValues\": null,\n    \"sentences\": null\n  }\n}\n"},
		{name: "list_plugins", tool: "list_plugins", args: map[string]any{"offset": 1, "limit": 2}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Plugins, executionusecase.ListPluginsRequest{PageRequest: page},
				&executionusecase.ListPluginsResult{Items: []executionusecase.Plugin{{ID: "vault"}}, Total: 3, EventID: "E"}, nil)
		}, want: `{"items":[{"id":"vault"}],"total":3}`},
		{name: "list_projects", tool: "list_projects", setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Projects, consoleusecase.ListProjectsRequest{},
				&consoleusecase.ListProjectsResult{Items: []consoleusecase.ProjectItem{{Project: *project}}, Total: 1}, nil)
		}, want: `{"items":[{"kind":"git","name":"checkout","numberOfExecutions":0,"numberOfFeatures":0,"numberOfRunningExecutions":0,"path":"/home/projects/checkout","tags":[]}],"total":1}`},
		{name: "get_project", tool: "get_project", args: map[string]any{"name": "checkout"}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Project, projectusecase.GetProjectRequest{Name: "checkout"}, project, nil)
		}, want: projectJSON},
		{name: "add_project", tool: "add_project", args: map[string]any{
			"uri": "https://example.com/r.git", "name": "checkout", "ref": "main", "subPath": "features", "description": "d", "tags": []string{"a"},
		}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.AddProject, projectusecase.AddProjectRequest{
				URI: "https://example.com/r.git", Ref: "main", SubPath: "features", Name: "checkout", Description: "d", Tags: []string{"a"},
			}, project, nil)
		}, want: projectJSON},
		{name: "fetch_project", tool: "fetch_project", args: map[string]any{"name": "checkout"}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.FetchProject, projectusecase.FetchProjectRequest{Name: "checkout"}, &projectusecase.FetchProjectResult{Commit: "abc"}, nil)
		}, want: `{"commit":"abc"}`},
		{name: "update_project", tool: "update_project", args: map[string]any{"name": "checkout", "ref": "v2"}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.UpdateProject, projectusecase.UpdateProjectRequest{Name: "checkout", Ref: "v2"}, project, nil)
		}, want: projectJSON},
		{name: "remove_project", tool: "remove_project", args: map[string]any{"name": "checkout"}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.RemoveProject, projectusecase.RemoveProjectRequest{Name: "checkout"}, &projectusecase.RemoveProjectResult{}, nil)
		}, want: `{}`},
		{name: "read_project_file", tool: "read_project_file", args: map[string]any{"project": "checkout", "path": "a.feature", "commit": "abc"},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.ProjectFile, projectusecase.ReadProjectFileRequest{Project: "checkout", Commit: "abc", Path: "a.feature"},
					&projectusecase.ReadProjectFileResult{MaskedText: "Feature: a"}, nil)
			}, want: "Feature: a"},
		{name: "list_project_parameters", tool: "list_project_parameters", args: map[string]any{"project": "checkout", "commit": "abc", "scenario": []string{"a.feature"}},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.Parameters, executionusecase.ListProjectParametersRequest{Project: "checkout", Commit: "abc", Scenario: []string{"a.feature"}},
					&executionusecase.ListProjectParametersResult{Items: []executionusecase.ProjectParameter{{Name: "env", Schema: executionusecase.ParameterSchema{Type: "string"}}}, Total: 1}, nil)
			}, want: `{"items":[{"name":"env","numberOfScenarios":0,"required":false,"schema":{"type":"string"}}],"total":1}`},
		{name: "list_project_presets", tool: "list_project_presets", args: map[string]any{"project": "checkout", "scenario": []string{"a.feature"}},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.Presets, executionusecase.ListProjectPresetsRequest{Project: "checkout", Scenario: []string{"a.feature"}},
					&executionusecase.ListProjectPresetsResult{Page: appusecase.Page[executionusecase.ProjectPreset]{Items: []executionusecase.ProjectPreset{preset}, Total: 1}}, nil)
			}, want: `{"items":[` + presetJSON + `],"total":1}`},
		{name: "create_project_preset", tool: "create_project_preset", args: map[string]any{"project": "checkout", "name": "staging", "values": map[string]string{"env": "staging"}},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.CreatePreset, executionusecase.CreateProjectPresetRequest{Project: "checkout", Name: "staging", Values: map[string]string{"env": "staging"}}, &preset, nil)
			}, want: presetJSON},
		{name: "update_project_preset", tool: "update_project_preset", args: map[string]any{"project": "checkout", "preset": "stage", "name": "staging"},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.UpdatePreset, executionusecase.UpdateProjectPresetRequest{Project: "checkout", Preset: "stage", Name: new("staging")}, &preset, nil)
			}, want: presetJSON},
		{name: "remove_project_preset", tool: "remove_project_preset", args: map[string]any{"project": "checkout", "preset": "staging"},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.RemovePreset, executionusecase.RemoveProjectPresetRequest{Project: "checkout", Preset: "staging"}, &executionusecase.RemoveProjectPresetResult{}, nil)
			}, want: `{}`},
		{name: "validate", tool: "validate", args: map[string]any{"project": "checkout", "scenario": []string{"a.feature"}}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Validate, executionusecase.ValidateRequest{Project: "checkout", Scenario: []string{"a.feature"}}, &executionusecase.ValidateResult{State: "OK"}, nil)
		}, want: `{"state":"OK"}`},
		{name: "start_execution", tool: "start_execution", args: map[string]any{
			"name": "nightly", "project": "checkout", "commit": "abc", "scenario": []string{"a.feature"}, "parameters": map[string]string{"env": "dev"},
			"maximumConcurrency": 2, "tags": []string{"t"}, "description": "d",
		}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.StartExecution, executionusecase.CreateExecutionRequest{
				Name: "nightly", Project: "checkout", Commit: "abc", Scenario: []string{"a.feature"}, Parameters: map[string]string{"env": "dev"},
				MaximumConcurrency: 2, Tags: []string{"t"}, Description: "d",
			}, execution, nil)
		}, want: executionJSON},
		{name: "get_execution", tool: "get_execution", args: map[string]any{"id": testID}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Execution, executionusecase.GetExecutionRequest{ID: testID}, execution, nil)
		}, want: executionJSON},
		{name: "list_executions", tool: "list_executions", args: map[string]any{"project": "checkout", "state": []string{"RUNNING"}, "limit": 2, "offset": 1},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.Executions, executionusecase.ListExecutionsRequest{Project: "checkout", State: []executionusecase.ExecutionState{"RUNNING"}, PageRequest: page},
					&executionusecase.ListExecutionsResult{Items: []executionusecase.Execution{*execution}, Total: 1}, nil)
			}, want: `{"items":[` + executionJSON + `],"total":1}`},
		{name: "cancel_execution", tool: "cancel_execution", args: map[string]any{"id": testID}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.CancelExecution, executionusecase.CancelExecutionRequest{ID: testID, State: "CANCELLING"}, execution, nil)
		}, want: executionJSON},
		{name: "delete_execution", tool: "delete_execution", args: map[string]any{"id": testID}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.DeleteExecution, executionusecase.DeleteExecutionRequest{ID: testID}, &executionusecase.DeleteExecutionResult{}, nil)
		}, want: `{}`},
		{name: "list_features", tool: "list_features", args: map[string]any{"executionId": testID}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.Features, executionusecase.ListFeaturesRequest{ExecutionID: testID},
				&executionusecase.ListFeaturesResult{Items: []executionusecase.Feature{}, Total: 0}, nil)
		}, want: `{"items":[],"total":0}`},
		{name: "list_scenarios", tool: "list_scenarios", args: map[string]any{"executionId": testID, "featureId": "F", "state": "FAILED"},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.Scenarios, executionusecase.ListScenariosRequest{ExecutionID: testID, FeatureID: "F", State: "FAILED"},
					&executionusecase.ListScenariosResult{Items: []executionusecase.Scenario{}, Total: 0}, nil)
			}, want: `{"items":[],"total":0}`},
		{name: "read_scenario_log", tool: "read_scenario_log", args: map[string]any{"executionId": testID, "scenarioId": "S"}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.ScenarioLog, executionusecase.ReadScenarioLogRequest{ExecutionID: testID, ScenarioID: "S"},
				&executionusecase.ReadScenarioLogResult{Items: []executionusecase.LogEntry{{Message: "hi"}}, Total: 1}, nil)
		}, want: `{"items":[{"message":"hi"}],"total":1}`},
		{name: "wait_execution", tool: "wait_execution", args: map[string]any{"id": testID, "timeout": 5}, setup: func(t *testing.T, in *serverParams) {
			expect(t, &in.WaitExecution, executionusecase.WaitExecutionRequest{ID: testID, Timeout: 5 * time.Second}, execution, nil)
		}, want: executionJSON},
		{name: "wait_execution with a huge timeout stays out of range", tool: "wait_execution", args: map[string]any{"id": testID, "timeout": 1 << 40},
			setup: func(t *testing.T, in *serverParams) {
				expect(t, &in.WaitExecution, executionusecase.WaitExecutionRequest{ID: testID, Timeout: 51 * time.Second}, execution, nil)
			}, want: executionJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := newTestParams()
			tt.setup(t, &in)
			session := connect(t, in, nil)

			// Act
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})

			// Assert
			require.NoError(t, err)
			assert.False(t, res.IsError, textOf(t, res))
			assert.Equal(t, tt.want, textOf(t, res))
		})
	}
}

func TestToolErrorsAreMasked(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "a refusal is the API's error body, masked",
			err: &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeInvalidRequest, Reason: "the project cannot be read",
				Message: `token "` + testSecret + `" refused`, Detail: []appusecase.FieldError{appusecase.InvalidField("name", "holds <"+testSecret+">")}},
			want: `{"code":"INVALID_REQUEST","reason":"the project cannot be read","message":"token \"***\" refused",` +
				`"detail":[{"field":"name","code":"INVALID_REQUEST","reason":"holds ` + "\\u003c***\\u003e" + `"}]}`,
		},
		{name: "any other error is masked whole", err: errors.New("git: " + testSecret + " failed"), want: "git: *** failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := newTestParams()
			expect(t, &in.Project, projectusecase.GetProjectRequest{Name: "checkout"}, nil, tt.err)
			session := connect(t, in, nil)

			// Act
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_project", Arguments: map[string]any{"name": "checkout"}})

			// Assert
			require.NoError(t, err)
			assert.True(t, res.IsError)
			assert.Equal(t, tt.want, textOf(t, res))
			assert.NotContains(t, textOf(t, res), testSecret)
		})
	}
}

func TestWaitExecutionToolNotifiesProgress(t *testing.T) {
	running := executionusecase.Execution{ID: testID, State: "RUNNING"}
	running.ScenarioCount.Passed, running.ScenarioCount.Running, running.ScenarioCount.Pending = 1, 1, 1
	tests := []struct {
		name string
		meta mcp.Meta
		want []mcp.ProgressNotificationParams
	}{
		{name: "with a progress token", meta: mcp.Meta{"progressToken": "t1"},
			want: []mcp.ProgressNotificationParams{{ProgressToken: "t1", Progress: 1, Total: 3, Message: "RUNNING"}}},
		{name: "without one", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := newTestParams()
			wait := &usecasemock.MockBasedUseCase[executionusecase.WaitExecutionRequest, *executionusecase.WaitExecutionResult]{}
			wait.On("Execute", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				if progress := args.Get(1).(executionusecase.WaitExecutionRequest).Progress; progress != nil {
					progress(running)
				}
			}).Return(&running, nil).Once()
			in.WaitExecution = wait
			var mu sync.Mutex
			var got []mcp.ProgressNotificationParams
			session := connect(t, in, &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
				mu.Lock()
				defer mu.Unlock()
				got = append(got, mcp.ProgressNotificationParams{ProgressToken: req.Params.ProgressToken, Progress: req.Params.Progress, Total: req.Params.Total, Message: req.Params.Message})
			}})

			// Act
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Meta: tt.meta, Name: "wait_execution", Arguments: map[string]any{"id": testID}})

			// Assert
			require.NoError(t, err)
			assert.False(t, res.IsError)
			wait.AssertExpectations(t)
			assert.Eventually(t, func() bool {
				mu.Lock()
				defer mu.Unlock()
				return len(got) == len(tt.want)
			}, time.Second, 10*time.Millisecond)
			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, tt.want, got)
		})
	}
}
