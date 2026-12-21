package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
	"go.uber.org/fx"
)

type serverParams struct {
	fx.In
	Config          Config
	Info            appusecase.UseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]
	Vocabulary      appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]
	Plugins         appusecase.UseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]
	Projects        appusecase.UseCase[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult]
	Project         appusecase.UseCase[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult]
	AddProject      appusecase.UseCase[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult]
	FetchProject    appusecase.UseCase[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult]
	UpdateProject   appusecase.UseCase[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult]
	RemoveProject   appusecase.UseCase[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult]
	ProjectFile     appusecase.UseCase[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult]
	Features        appusecase.UseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]
	Scenarios       appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	Parameters      appusecase.UseCase[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult]
	Presets         appusecase.UseCase[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult]
	CreatePreset    appusecase.UseCase[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult]
	UpdatePreset    appusecase.UseCase[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult]
	RemovePreset    appusecase.UseCase[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult]
	Validate        appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
	StartExecution  appusecase.UseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
	Execution       appusecase.UseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	Executions      appusecase.UseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]
	CancelExecution appusecase.UseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
	DeleteExecution appusecase.UseCase[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult]
	ScenarioLog     appusecase.UseCase[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult]
	WaitExecution   appusecase.UseCase[executionusecase.WaitExecutionRequest, *executionusecase.WaitExecutionResult]
}

// A tool and the web API's route over the same use case never differ.
func (in serverParams) addTools(s *mcp.Server) {
	mask := in.Config.Mask
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	destructive := &mcp.ToolAnnotations{DestructiveHint: new(true)}

	mcp.AddTool(s, &mcp.Tool{Name: "get_info", Annotations: readOnly,
		Description: "Sauron's version, its home folder and the configured repository and engine."},
		tool(in.Info, mask, func(noInput) consoleusecase.GetInfoRequest { return consoleusecase.GetInfoRequest{} }))
	mcp.AddTool(s, &mcp.Tool{Name: "get_vocabulary", Annotations: readOnly,
		Description: "Every sentence a feature file may use, with its parameters and an example, as a JSON document. A step of a feature file must be one of these sentences, copied with its placeholders filled; a sentence that is not here fails validation. The list depends on the configuration and its plugins, so read it again after either changes."},
		textTool(in.Vocabulary, mask, func(noInput) executionusecase.GetVocabularyRequest { return executionusecase.GetVocabularyRequest{} },
			func(v *executionusecase.Vocabulary) (string, error) {
				b, err := v.Encode(appusecase.DocumentFormatJSON)
				return string(b), err
			}))
	mcp.AddTool(s, &mcp.Tool{Name: "list_plugins", Annotations: readOnly,
		Description: "The plugins Sauron launched, with their settings; a sensitive setting has no value."},
		listTool(in.Plugins, mask, func(p pageInput) executionusecase.ListPluginsRequest {
			return executionusecase.ListPluginsRequest{PageRequest: p.pageRequest()}
		}))
	in.addProjectTools(s, readOnly, destructive)
	in.addPresetTools(s, readOnly, destructive)
	in.addExecutionTools(s, readOnly, destructive)
}

func (in serverParams) addProjectTools(s *mcp.Server, readOnly, destructive *mcp.ToolAnnotations) {
	mask := in.Config.Mask
	mcp.AddTool(s, &mcp.Tool{Name: "list_projects", Annotations: readOnly,
		Description: "The projects in Sauron's home, by name, each with its latest execution."},
		listTool(in.Projects, mask, func(p pageInput) consoleusecase.ListProjectsRequest {
			return consoleusecase.ListProjectsRequest{PageRequest: p.pageRequest()}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "get_project", Annotations: readOnly,
		Description: "A project. A local project's path is where its .feature files are written, directly in it or one folder down; a Git project's path is Sauron's clone, which fetch_project and update_project hard-reset."},
		tool(in.Project, mask, func(p projectNameInput) projectusecase.GetProjectRequest {
			return projectusecase.GetProjectRequest{Name: p.Name}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "add_project",
		Description: "Clones a Git repository into Sauron's home as a project."},
		tool(in.AddProject, mask, func(p addProjectInput) projectusecase.AddProjectRequest { return projectusecase.AddProjectRequest(p) }))
	mcp.AddTool(s, &mcp.Tool{Name: "fetch_project",
		Description: "Fetches a Git project's ref and hard-resets Sauron's clone to it, discarding preset files written in it: push your changes from your own checkout first."},
		tool(in.FetchProject, mask, func(p projectNameInput) projectusecase.FetchProjectRequest {
			return projectusecase.FetchProjectRequest{Name: p.Name}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "update_project",
		Description: "Switches a Git project to another branch, tag or commit and hard-resets Sauron's clone to it."},
		tool(in.UpdateProject, mask, func(p updateProjectInput) projectusecase.UpdateProjectRequest {
			return projectusecase.UpdateProjectRequest{Name: p.Name, Ref: p.Ref}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "remove_project", Annotations: destructive,
		Description: "Removes a project and its folder from Sauron's home, with its kept executions. It acts at once, with no confirmation."},
		tool(in.RemoveProject, mask, func(p projectNameInput) projectusecase.RemoveProjectRequest {
			return projectusecase.RemoveProjectRequest{Name: p.Name}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "read_project_file", Annotations: readOnly,
		Description: "A text file of a project, as text, with secrets masked."},
		textTool(in.ProjectFile, mask, func(p readProjectFileInput) projectusecase.ReadProjectFileRequest {
			return projectusecase.ReadProjectFileRequest{Project: p.Project, Commit: p.Commit, Path: p.Path}
		}, func(f *projectusecase.ReadProjectFileResult) (string, error) { return f.MaskedText, nil }))
	mcp.AddTool(s, &mcp.Tool{Name: "list_project_parameters", Annotations: readOnly,
		Description: "The parameters a project's scenarios use, with their schema, default and shared value."},
		listTool(in.Parameters, mask, func(p listProjectParametersInput) executionusecase.ListProjectParametersRequest {
			return executionusecase.ListProjectParametersRequest{Project: p.Project, Commit: p.Commit, Scenario: p.Scenario, PageRequest: p.pageRequest()}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "validate", Annotations: readOnly,
		Description: "Checks a project's feature files against the vocabulary and its parameters, without running them. Call it after every edit and before start_execution, and fix every problem it reports. Each problem names its file, line and type. It runs no scenario."},
		tool(in.Validate, mask, func(p validateInput) executionusecase.ValidateRequest {
			return executionusecase.ValidateRequest{Project: p.Project, Commit: p.Commit, Scenario: p.Scenario}
		}))
}

func (in serverParams) addPresetTools(s *mcp.Server, readOnly, destructive *mcp.ToolAnnotations) {
	mask := in.Config.Mask
	presets := appusecase.NewUseCase(func(ctx context.Context, req executionusecase.ListProjectPresetsRequest) (*appusecase.Page[executionusecase.ProjectPreset], error) {
		out, err := in.Presets.Execute(ctx, req)
		if err != nil {
			return nil, err
		}
		return &out.Page, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "list_project_presets", Annotations: readOnly,
		Description: "A project's presets: each one's file, tag, values and how many scenarios its @sauron_preset_<name> tag names."},
		listTool(presets, mask, func(p listProjectPresetsInput) executionusecase.ListProjectPresetsRequest {
			return executionusecase.ListProjectPresetsRequest{Project: p.Project, Commit: p.Commit, Scenario: p.Scenario, PageRequest: p.pageRequest()}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "create_project_preset",
		Description: "Writes a new preset file, <name>.preset.yaml, in the project. A Git project's file is written in Sauron's clone, never committed: a fetch discards it."},
		tool(in.CreatePreset, mask, func(p createPresetInput) executionusecase.CreateProjectPresetRequest {
			return executionusecase.CreateProjectPresetRequest{Project: p.Project, Name: p.Name, Values: p.Values}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "update_project_preset",
		Description: "Renames a preset, replaces its values, or both. A rename leaves the scenarios tagged with the old name without a preset: list_project_presets says how many use it."},
		tool(in.UpdatePreset, mask, func(p updatePresetInput) executionusecase.UpdateProjectPresetRequest {
			return executionusecase.UpdateProjectPresetRequest{Project: p.Project, Preset: p.Preset, Name: p.Name, Values: p.Values}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "remove_project_preset", Annotations: destructive,
		Description: "Deletes a preset's file, with no confirmation. The scenarios tagged with it are left without a preset: list_project_presets says how many use it."},
		tool(in.RemovePreset, mask, func(p presetInput) executionusecase.RemoveProjectPresetRequest {
			return executionusecase.RemoveProjectPresetRequest{Project: p.Project, Preset: p.Preset}
		}))
}

func (in serverParams) addExecutionTools(s *mcp.Server, readOnly, destructive *mcp.ToolAnnotations) {
	mask := in.Config.Mask
	mcp.AddTool(s, &mcp.Tool{Name: "start_execution",
		Description: "Starts running a project's scenarios against the real repository and pipelines: its steps act on them. Validate first, and start one only when the user asked for a run. It returns the execution at once; wait_execution waits for it, and cancel_execution stops it."},
		tool(in.StartExecution, mask, func(p startExecutionInput) executionusecase.CreateExecutionRequest {
			return executionusecase.CreateExecutionRequest{Name: p.Name, Project: p.Project, Commit: p.Commit, Scenario: p.Scenario,
				Parameters: p.Parameters, MaximumConcurrency: p.MaximumConcurrency, Tags: p.Tags, Description: p.Description}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "get_execution", Annotations: readOnly,
		Description: "An execution, with its state and how many of its scenarios are in each state."},
		tool(in.Execution, mask, func(p executionIDInput) executionusecase.GetExecutionRequest {
			return executionusecase.GetExecutionRequest{ID: p.ID}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "list_executions", Annotations: readOnly,
		Description: "The executions Sauron keeps, oldest first."},
		listTool(in.Executions, mask, func(p listExecutionsInput) executionusecase.ListExecutionsRequest {
			states := make([]executionusecase.ExecutionState, 0, len(p.State))
			for _, state := range p.State {
				states = append(states, executionusecase.ExecutionState(state))
			}
			return executionusecase.ListExecutionsRequest{Project: p.Project, State: states, PageRequest: p.pageRequest()}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "wait_execution", Annotations: readOnly,
		Description: "Waits until an execution's state changes, it ends, or the timeout passes, and returns it; a timeout is no error. With a progress token, it reports finished scenarios while it waits."},
		waitTool(in.WaitExecution, mask))
	mcp.AddTool(s, &mcp.Tool{Name: "cancel_execution",
		Description: "Cancels a running execution: its scenarios stop and clean up. It acts at once, with no confirmation."},
		tool(in.CancelExecution, mask, func(p executionIDInput) executionusecase.CancelExecutionRequest {
			return executionusecase.CancelExecutionRequest{ID: p.ID, State: cancelling}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "delete_execution", Annotations: destructive,
		Description: "Deletes a finished execution and its report. It acts at once, with no confirmation."},
		tool(in.DeleteExecution, mask, func(p executionIDInput) executionusecase.DeleteExecutionRequest {
			return executionusecase.DeleteExecutionRequest{ID: p.ID}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "list_features", Annotations: readOnly,
		Description: "An execution's feature files, with how many of their scenarios are in each state."},
		listTool(in.Features, mask, func(p executionPageInput) executionusecase.ListFeaturesRequest {
			return executionusecase.ListFeaturesRequest{ExecutionID: p.ExecutionID, PageRequest: p.pageRequest()}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "list_scenarios", Annotations: readOnly,
		Description: "An execution's scenarios, with their state, error and current step."},
		listTool(in.Scenarios, mask, func(p listScenariosInput) executionusecase.ListScenariosRequest {
			return executionusecase.ListScenariosRequest{ExecutionID: p.ExecutionID, FeatureID: p.FeatureID, State: p.State, PageRequest: p.pageRequest()}
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "read_scenario_log", Annotations: readOnly,
		Description: "A scenario's log entries, in the order they were written."},
		listTool(in.ScenarioLog, mask, func(p readScenarioLogInput) executionusecase.ReadScenarioLogRequest {
			return executionusecase.ReadScenarioLogRequest{ExecutionID: p.ExecutionID, ScenarioID: p.ScenarioID, PageRequest: appusecase.PageRequest{Offset: p.Offset, Limit: p.Limit}}
		}))
}
