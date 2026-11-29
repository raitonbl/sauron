package rest

import (
	"strconv"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// pageRequest is embedded by every list's request. Its fields are strings so that every bad
// value is a validator detail, reported together; max=18 keeps a valid value inside an int.
type pageRequest struct {
	Offset string `form:"offset" binding:"omitempty,number,max=18"`
	Limit  string `form:"limit"  binding:"omitempty,number,max=18,startsnotwith=0"`
}

// request reads a validated query: absent is 0, and a limit of 0 is all.
func (p pageRequest) request() usecase.PageRequest {
	offset, _ := strconv.Atoi(p.Offset)
	limit, _ := strconv.Atoi(p.Limit)
	return usecase.PageRequest{Offset: offset, Limit: limit}
}

// createExecutionRequest converts to usecase.CreateExecutionRequest: same fields, its own tags.
type createExecutionRequest struct {
	Name               string            `json:"name"               binding:"required"`
	Path               string            `json:"path"               binding:"required"`
	Parameters         map[string]string `json:"parameters"`
	MaximumConcurrency int               `json:"maximumConcurrency" binding:"min=0"`
	ReportDirectory    string            `json:"reportDirectory"    binding:"required"`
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

type validateRequest struct {
	Path string `json:"path" binding:"required"`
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
