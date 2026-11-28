package usecase

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/service"
)

var (
	executionStateWords = []service.State{
		service.StateStarting, service.StateRunning, service.StateCancelling,
		service.StatePassed, service.StateFailed, service.StateErrored, service.StateCancelled,
	}
	scenarioStateWords = []service.State{
		service.StateWaiting, service.StateRunning, service.StatePassed, service.StateFailed,
		service.StateErrored, service.StateSkipped, service.StateCancelled,
	}
)

type ListExecutionsRequest struct {
	State ExecutionState
	PageRequest
}

type ListExecutionsResult = Page[Execution]

func NewListExecutionsUseCase(registry *executionRegistry) UseCase[ListExecutionsRequest, *ListExecutionsResult] {
	return UseCaseFunc[ListExecutionsRequest, *ListExecutionsResult](
		func(_ context.Context, req ListExecutionsRequest) (*ListExecutionsResult, error) {
			if req.State != "" && !slices.Contains(executionStateWords, req.State) {
				return nil, notAState("the list cannot be filtered")
			}
			// The hub's id is read first, so every snapshot reflects at least that event.
			eventID := registry.hub.lastEventID()
			registry.mu.RLock()
			all := make([]Execution, 0, len(registry.executions))
			for _, e := range registry.executions {
				if v := e.snapshot(); req.State == "" || v.State == req.State {
					all = append(all, v)
				}
			}
			registry.mu.RUnlock()
			slices.SortFunc(all, func(a, b Execution) int { return strings.Compare(a.ID, b.ID) })
			return newPage(all, req.PageRequest, eventID), nil
		})
}

type GetExecutionRequest struct {
	ID string
}

type GetExecutionResult = Execution

func NewGetExecutionUseCase(registry *executionRegistry) UseCase[GetExecutionRequest, *GetExecutionResult] {
	return UseCaseFunc[GetExecutionRequest, *GetExecutionResult](
		func(_ context.Context, req GetExecutionRequest) (*GetExecutionResult, error) {
			e, err := registry.find(req.ID)
			if err != nil {
				return nil, err
			}
			v := e.snapshot()
			return &v, nil
		})
}

type ListFeaturesRequest struct {
	ExecutionID string
	PageRequest
}

type ListFeaturesResult = Page[Feature]

func NewListFeaturesUseCase(registry *executionRegistry) UseCase[ListFeaturesRequest, *ListFeaturesResult] {
	return UseCaseFunc[ListFeaturesRequest, *ListFeaturesResult](
		func(_ context.Context, req ListFeaturesRequest) (*ListFeaturesResult, error) {
			e, err := registry.find(req.ExecutionID)
			if err != nil {
				return nil, err
			}
			all, eventID := e.features()
			return newPage(all, req.PageRequest, eventID), nil
		})
}

type ListScenariosRequest struct {
	ExecutionID string
	FeatureID   string
	State       string
	PageRequest
}

// ListScenariosResult holds the list form: no step and no engine.
type ListScenariosResult = Page[Scenario]

func NewListScenariosUseCase(registry *executionRegistry) UseCase[ListScenariosRequest, *ListScenariosResult] {
	return UseCaseFunc[ListScenariosRequest, *ListScenariosResult](
		func(_ context.Context, req ListScenariosRequest) (*ListScenariosResult, error) {
			if req.State != "" && !slices.Contains(scenarioStateWords, service.State(req.State)) {
				return nil, notAState("the list cannot be filtered")
			}
			e, err := registry.find(req.ExecutionID)
			if err != nil {
				return nil, err
			}
			all, eventID := e.scenarios(req.FeatureID, req.State)
			return newPage(all, req.PageRequest, eventID), nil
		})
}

type GetScenarioRequest struct {
	ExecutionID, ScenarioID string
}

// GetScenarioResult is the full form, with step and engine.
type GetScenarioResult = Scenario

func NewGetScenarioUseCase(registry *executionRegistry) UseCase[GetScenarioRequest, *GetScenarioResult] {
	return UseCaseFunc[GetScenarioRequest, *GetScenarioResult](
		func(_ context.Context, req GetScenarioRequest) (*GetScenarioResult, error) {
			e, err := registry.find(req.ExecutionID)
			if err != nil {
				return nil, err
			}
			s, _, err := e.scenario(req.ScenarioID)
			if err != nil {
				return nil, err
			}
			return &s, nil
		})
}

func notAState(reason string) *Error {
	return invalidRequest(reason, []FieldError{{Field: "state", Code: CodeInvalidRequest, Reason: "not a state"}}, nil)
}

// features are copies, in the order written, with the last event they reflect.
func (e *execution) features() ([]Feature, string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Feature, 0, len(e.state.Features))
	for _, f := range e.state.Features {
		out = append(out, featureOf(f))
	}
	return out, e.hub.lastEventID()
}

// scenarios are list-form copies in the order written; an empty featureID or state does not filter.
func (e *execution) scenarios(featureID, state string) ([]Scenario, string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := []Scenario{}
	for s := range e.state.Scenarios() {
		if (featureID == "" || s.FeatureID == featureID) && (state == "" || string(s.State) == state) {
			out = append(out, scenarioOf(s, false))
		}
	}
	return out, e.hub.lastEventID()
}

// scenario is the full form.
func (e *execution) scenario(id string) (Scenario, string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s := e.scenarioState(id)
	if s == nil {
		return Scenario{}, "", notFound("scenario", id)
	}
	out := scenarioOf(s, true)
	out.EventID = e.hub.lastEventID()
	return out, out.EventID, nil
}

// scenarioFile reads name in the scenario's report folder; the state is a copy, taken under the execution's lock.
func (r *executionRegistry) scenarioFile(executionID, scenarioID, name string) ([][]byte, service.ScenarioState, error) {
	e, err := r.find(executionID)
	if err != nil {
		return nil, service.ScenarioState{}, err
	}
	e.mu.RLock()
	s := e.scenarioState(scenarioID)
	if s == nil {
		e.mu.RUnlock()
		return nil, service.ScenarioState{}, notFound("scenario", scenarioID)
	}
	scenario := *s
	scenario.Steps = slices.Clone(s.Steps)
	dir := filepath.Join(e.view.ReportDirectory, filepath.FromSlash(s.Directory))
	e.mu.RUnlock()
	lines, err := readCompleteLines(filepath.Join(dir, name))
	if err != nil {
		return nil, service.ScenarioState{}, fmt.Errorf("read scenario: %w", err)
	}
	return lines, scenario, nil
}

// scenarioState is nil when unknown; the caller holds the lock.
func (e *execution) scenarioState(id string) *service.ScenarioState {
	for s := range e.state.Scenarios() {
		if s.Scenario.Pickle != nil && s.Scenario.Id == id {
			return s
		}
	}
	return nil
}
