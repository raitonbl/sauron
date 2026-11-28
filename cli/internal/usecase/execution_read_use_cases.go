package usecase

import (
	"context"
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
	State  ExecutionState
	Offset int
	Limit  int
}

type ListExecutionsResult = Page[Execution]

type listExecutionsUseCase struct {
	registry *executionRegistry
}

func NewListExecutionsUseCase(registry *executionRegistry) UseCase[ListExecutionsRequest, *ListExecutionsResult] {
	return &listExecutionsUseCase{registry: registry}
}

func (u *listExecutionsUseCase) Execute(_ context.Context, req ListExecutionsRequest) (*ListExecutionsResult, error) {
	if req.State != "" && !slices.Contains(executionStateWords, req.State) {
		return nil, notAState("the list cannot be filtered")
	}
	// The hub's id is read first, so every snapshot reflects at least that event.
	eventID := u.registry.hub.lastEventID()
	u.registry.mu.RLock()
	all := make([]Execution, 0, len(u.registry.executions))
	for _, e := range u.registry.executions {
		if v := e.snapshot(); req.State == "" || v.State == req.State {
			all = append(all, v)
		}
	}
	u.registry.mu.RUnlock()
	slices.SortFunc(all, func(a, b Execution) int { return strings.Compare(a.ID, b.ID) })
	return &ListExecutionsResult{Items: paginate(all, req.Offset, req.Limit), Total: len(all), EventID: eventID}, nil
}

type GetExecutionRequest struct {
	ID string
}

type GetExecutionResult = Execution

type getExecutionUseCase struct {
	registry *executionRegistry
}

func NewGetExecutionUseCase(registry *executionRegistry) UseCase[GetExecutionRequest, *GetExecutionResult] {
	return &getExecutionUseCase{registry: registry}
}

func (u *getExecutionUseCase) Execute(_ context.Context, req GetExecutionRequest) (*GetExecutionResult, error) {
	e, err := u.registry.find(req.ID)
	if err != nil {
		return nil, err
	}
	v := e.snapshot()
	return &v, nil
}

type ListFeaturesRequest struct {
	ExecutionID string
	Offset      int
	Limit       int
}

type ListFeaturesResult = Page[Feature]

type listFeaturesUseCase struct {
	registry *executionRegistry
}

func NewListFeaturesUseCase(registry *executionRegistry) UseCase[ListFeaturesRequest, *ListFeaturesResult] {
	return &listFeaturesUseCase{registry: registry}
}

func (u *listFeaturesUseCase) Execute(_ context.Context, req ListFeaturesRequest) (*ListFeaturesResult, error) {
	e, err := u.registry.find(req.ExecutionID)
	if err != nil {
		return nil, err
	}
	all, eventID := e.features()
	return &ListFeaturesResult{Items: paginate(all, req.Offset, req.Limit), Total: len(all), EventID: eventID}, nil
}

type ListScenariosRequest struct {
	ExecutionID string
	FeatureID   string
	State       string
	Offset      int
	Limit       int
}

// ListScenariosResult holds the list form: no step and no engine.
type ListScenariosResult = Page[Scenario]

type listScenariosUseCase struct {
	registry *executionRegistry
}

func NewListScenariosUseCase(registry *executionRegistry) UseCase[ListScenariosRequest, *ListScenariosResult] {
	return &listScenariosUseCase{registry: registry}
}

func (u *listScenariosUseCase) Execute(_ context.Context, req ListScenariosRequest) (*ListScenariosResult, error) {
	if req.State != "" && !slices.Contains(scenarioStateWords, service.State(req.State)) {
		return nil, notAState("the list cannot be filtered")
	}
	e, err := u.registry.find(req.ExecutionID)
	if err != nil {
		return nil, err
	}
	all, eventID := e.scenarios(req.FeatureID, req.State)
	return &ListScenariosResult{Items: paginate(all, req.Offset, req.Limit), Total: len(all), EventID: eventID}, nil
}

type GetScenarioRequest struct {
	ExecutionID, ScenarioID string
}

// GetScenarioResult is the full form, with step and engine.
type GetScenarioResult = Scenario

type getScenarioUseCase struct {
	registry *executionRegistry
}

func NewGetScenarioUseCase(registry *executionRegistry) UseCase[GetScenarioRequest, *GetScenarioResult] {
	return &getScenarioUseCase{registry: registry}
}

func (u *getScenarioUseCase) Execute(_ context.Context, req GetScenarioRequest) (*GetScenarioResult, error) {
	e, err := u.registry.find(req.ExecutionID)
	if err != nil {
		return nil, err
	}
	s, _, err := e.scenario(req.ScenarioID)
	if err != nil {
		return nil, err
	}
	return &s, nil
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

// scenarioDirectory is the scenario's folder in the report; it may not exist yet.
func (e *execution) scenarioDirectory(id string) (string, Scenario, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s := e.scenarioState(id)
	if s == nil {
		return "", Scenario{}, notFound("scenario", id)
	}
	return filepath.Join(e.view.ReportDirectory, filepath.FromSlash(s.Directory)), scenarioOf(s, false), nil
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
