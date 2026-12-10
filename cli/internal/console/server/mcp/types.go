package mcp

import (
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

// The fields are named as the web API's bodies and queries; a field tagged omitempty is optional.

type noInput struct{}

type pageInput struct {
	Offset int `json:"offset,omitempty" jsonschema:"how many items to skip"`
	Limit  int `json:"limit,omitempty"  jsonschema:"the most items to return; absent or 0 returns all"`
}

func (p pageInput) pageRequest() appusecase.PageRequest {
	return appusecase.PageRequest{Offset: p.Offset, Limit: p.Limit}
}

type page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total" jsonschema:"how many items there are before offset and limit"`
}

type projectNameInput struct {
	Name string `json:"name" jsonschema:"the project's name"`
}

// Converts to projectusecase.AddProjectRequest: same fields, its own tags.
type addProjectInput struct {
	URI         string   `json:"uri"                   jsonschema:"the Git repository's URL"`
	Ref         string   `json:"ref,omitempty"         jsonschema:"the branch, tag or commit; absent is the default branch"`
	SubPath     string   `json:"subPath,omitempty"     jsonschema:"the project's folder inside the repository"`
	Name        string   `json:"name"                  jsonschema:"the project's name in Sauron's home"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

type updateProjectInput struct {
	Name string `json:"name" jsonschema:"the project's name"`
	Ref  string `json:"ref"  jsonschema:"the branch, tag or commit to switch to"`
}

type readProjectFileInput struct {
	Project string `json:"project"          jsonschema:"the project's name"`
	Path    string `json:"path"             jsonschema:"the file's path inside the project"`
	Commit  string `json:"commit,omitempty" jsonschema:"the commit to read; absent is the clone's current one"`
}

type listProjectParametersInput struct {
	Project  string   `json:"project"            jsonschema:"the project's name"`
	Commit   string   `json:"commit,omitempty"   jsonschema:"the commit to read; absent is the clone's current one"`
	Scenario []string `json:"scenario,omitempty" jsonschema:"only the parameters these scenarios use, each as <file>[:<line>]"`
	pageInput
}

type listProjectPresetsInput struct {
	Project  string   `json:"project"            jsonschema:"the project's name"`
	Commit   string   `json:"commit,omitempty"   jsonschema:"the commit to read; absent is the clone's current one"`
	Scenario []string `json:"scenario,omitempty" jsonschema:"only these scenarios are counted, each as <file>[:<line>]"`
	pageInput
}

type createPresetInput struct {
	Project string            `json:"project"          jsonschema:"the project's name"`
	Name    string            `json:"name"             jsonschema:"the preset's name: lowercase letters, digits, underscores and dashes, not starting with a dash"`
	Values  map[string]string `json:"values,omitempty" jsonschema:"by parameter name, the preset's value as text"`
}

type updatePresetInput struct {
	Project string            `json:"project"          jsonschema:"the project's name"`
	Preset  string            `json:"preset"           jsonschema:"the preset's name"`
	Name    *string           `json:"name,omitempty"   jsonschema:"the preset's new name; absent keeps it"`
	Values  map[string]string `json:"values,omitempty" jsonschema:"the preset's values, every other one removed; absent keeps them"`
}

type presetInput struct {
	Project string `json:"project" jsonschema:"the project's name"`
	Preset  string `json:"preset"  jsonschema:"the preset's name"`
}

type validateInput struct {
	Project  string   `json:"project"            jsonschema:"the project's name"`
	Commit   string   `json:"commit,omitempty"   jsonschema:"the commit to read; absent is the clone's current one"`
	Scenario []string `json:"scenario,omitempty" jsonschema:"the scenarios to check, each as <file>[:<line>]; absent checks every one"`
}

// Converts to executionusecase.CreateExecutionRequest: same fields, its own tags.
type startExecutionInput struct {
	Name               string            `json:"name"                         jsonschema:"the execution's name, unique among the project's running executions"`
	Project            string            `json:"project"                      jsonschema:"the project's name"`
	Commit             string            `json:"commit,omitempty"             jsonschema:"the commit to run; absent is the clone's current one"`
	Scenario           []string          `json:"scenario,omitempty"           jsonschema:"the scenarios to run, each as <file>[:<line>]; absent runs every one"`
	Parameters         map[string]string `json:"parameters,omitempty"         jsonschema:"the parameters' values, as text"`
	MaximumConcurrency int               `json:"maximumConcurrency,omitempty" jsonschema:"the most scenarios that run at once; absent or 0 is 1"`
	Tags               []string          `json:"tags,omitempty"`
	Description        string            `json:"description,omitempty"`
}

type executionIDInput struct {
	ID string `json:"id" jsonschema:"the execution's id"`
}

type listExecutionsInput struct {
	Project string   `json:"project,omitempty" jsonschema:"only this project's executions"`
	State   []string `json:"state,omitempty"   jsonschema:"only executions in one of these states"`
	pageInput
}

type executionPageInput struct {
	ExecutionID string `json:"executionId" jsonschema:"the execution's id"`
	pageInput
}

type listScenariosInput struct {
	ExecutionID string `json:"executionId"         jsonschema:"the execution's id"`
	FeatureID   string `json:"featureId,omitempty" jsonschema:"only this feature's scenarios"`
	State       string `json:"state,omitempty"     jsonschema:"only scenarios in this state"`
	pageInput
}

type readScenarioLogInput struct {
	ExecutionID string `json:"executionId"      jsonschema:"the execution's id"`
	ScenarioID  string `json:"scenarioId"       jsonschema:"the scenario's id"`
	Offset      int    `json:"offset,omitempty" jsonschema:"how many lines to skip"`
	Limit       int    `json:"limit,omitempty"  jsonschema:"the most lines to return, up to 10000; absent or 0 is 1000"`
}

type waitExecutionInput struct {
	ID      string `json:"id"                jsonschema:"the execution's id"`
	Timeout int    `json:"timeout,omitempty" jsonschema:"how many seconds to wait at most, up to 50; absent or 0 is 30"`
}

// Clamped first, so that a huge value cannot overflow into the allowed range; the use case refuses what is out of it.
func (in waitExecutionInput) timeout() time.Duration {
	return time.Duration(min(max(in.Timeout, -1), 51)) * time.Second
}
