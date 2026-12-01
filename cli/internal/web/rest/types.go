package rest

import (
	"strconv"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// The fields are strings so that every bad value is a validator detail, reported together; max=18 keeps a valid value inside an int.
type pageRequest struct {
	Offset string `form:"offset" binding:"omitempty,number,max=18"`
	Limit  string `form:"limit"  binding:"omitempty,number,max=18,startsnotwith=0"`
}

// Reads a validated query: absent is 0, and a limit of 0 is all.
func (p pageRequest) asPageRequest() usecase.PageRequest {
	offset, _ := strconv.Atoi(p.Offset)
	limit, _ := strconv.Atoi(p.Limit)
	return usecase.PageRequest{Offset: offset, Limit: limit}
}

// Converts to usecase.CreateExecutionRequest: same fields, its own tags.
type createExecutionRequest struct {
	Name               string            `json:"name"               binding:"required"`
	Collection         string            `json:"collection"         binding:"required"`
	Parameters         map[string]string `json:"parameters"`
	MaximumConcurrency int               `json:"maximumConcurrency" binding:"min=0"`
	Tags               []string          `json:"tags"`
	Description        string            `json:"description"`
}

type listExecutionsRequest struct {
	State string `form:"state"`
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

// The use case checks path, so that every refusal of it reads the same.
type readCollectionFileRequest struct {
	Path string `form:"path"`
}

type validateRequest struct {
	Collection string `json:"collection" binding:"required"`
}

// The responses embed the use case's type: a MarshalJSON on it would be promoted and drop href.
type executionResponse struct {
	usecase.Execution
	Href string `json:"href"`
}

type scenarioResponse struct {
	usecase.Scenario
	Href string `json:"href"`
}
