package rest

import (
	"strconv"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

// The fields are strings so that every bad value is a validator detail, reported together; max=18 keeps a valid value inside an int.
type pageRequest struct {
	Offset string `form:"offset" binding:"omitempty,number,max=18"`
	Limit  string `form:"limit"  binding:"omitempty,number,max=18,startsnotwith=0"`
}

// Reads a validated query: absent is 0.
func (p pageRequest) asPageRequest() appusecase.PageRequest {
	offset, _ := strconv.Atoi(p.Offset)
	limit, _ := strconv.Atoi(p.Limit)
	return appusecase.PageRequest{Offset: offset, Limit: limit}
}

// Converts to executionusecase.CreateExecutionRequest: same fields, its own tags.
type createExecutionRequest struct {
	Name               string            `json:"name"`
	Project            string            `json:"project"`
	Commit             string            `json:"commit"`
	Scenario           []string          `json:"scenario"`
	Parameters         map[string]string `json:"parameters"`
	Preset             string            `json:"preset"`
	MaximumConcurrency int               `json:"maximumConcurrency"`
	Tags               []string          `json:"tags"`
	Description        string            `json:"description"`
}

type listExecutionsRequest struct {
	Project string   `form:"project"`
	Name    string   `form:"name"`
	State   []string `form:"state"`
	pageRequest
}

type listScenariosRequest struct {
	FeatureID string `form:"featureId"`
	State     string `form:"state"`
	pageRequest
}

type subscribeEventsRequest struct {
	ExecutionID string `form:"executionId"`
}

type listProjectParametersRequest struct {
	Commit   string   `form:"commit"`
	Scenario []string `form:"scenario"`
	pageRequest
}

type listProjectPresetsRequest struct {
	Commit   string   `form:"commit"`
	Scenario []string `form:"scenario"`
	pageRequest
}

type listPresetScenariosRequest struct {
	Commit string `form:"commit"`
	pageRequest
}

type createPresetRequest struct {
	Name   string            `json:"name"`
	Values map[string]string `json:"values"`
}

// An absent member keeps what the preset has.
type updatePresetRequest struct {
	Name   *string           `json:"name"`
	Values map[string]string `json:"values"`
}

type listProjectTypesRequest struct {
	Commit string `form:"commit"`
	pageRequest
}

// The use case checks path, so that every refusal of it reads the same.
type readProjectFileRequest struct {
	Path   string `form:"path"`
	Commit string `form:"commit"`
}

type validateRequest struct {
	Project  string   `json:"project"`
	Commit   string   `json:"commit"`
	Scenario []string `json:"scenario"`
}

// Converts to projectusecase.AddProjectRequest: same fields, its own tags.
type addProjectRequest struct {
	URI         string   `json:"uri"`
	Ref         string   `json:"ref"`
	SubPath     string   `json:"subPath"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type browseRepositoryRequest struct {
	URI string `json:"uri"`
	Ref string `json:"ref"`
}

// The responses embed the use case's type: a MarshalJSON on it would be promoted and drop href.
type executionResponse struct {
	executionusecase.Execution
	Href string `json:"href"`
}

type projectResponse struct {
	projectusecase.Project
	Href string `json:"href"`
}

type projectItemResponse struct {
	consoleusecase.ProjectItem
	Href string `json:"href"`
}

type presetResponse struct {
	executionusecase.ProjectPreset
	Href string `json:"href"`
}

type scenarioResponse struct {
	executionusecase.Scenario
	Href string `json:"href"`
}
