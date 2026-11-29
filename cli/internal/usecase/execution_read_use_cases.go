package usecase

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type ListExecutionsRequest struct {
	State ExecutionState
	PageRequest
}

type ListExecutionsResult = Page[Execution]

func newListExecutionsUseCase(executions service.ExecutionService) UseCase[ListExecutionsRequest, *ListExecutionsResult] {
	return useCaseFunc[ListExecutionsRequest, *ListExecutionsResult](
		func(_ context.Context, req ListExecutionsRequest) (*ListExecutionsResult, error) {
			if req.State != "" && !slices.Contains(service.ExecutionStates, req.State) {
				return nil, notAState("the list cannot be filtered")
			}
			snapshots, eventID := executions.List()
			all := make([]Execution, 0, len(snapshots))
			for _, s := range snapshots {
				if req.State == "" || s.State == req.State {
					all = append(all, executionOf(s))
				}
			}
			return newPage(all, req.PageRequest, eventID), nil
		})
}

type GetExecutionRequest struct {
	ID string
}

type GetExecutionResult = Execution

func newGetExecutionUseCase(executions service.ExecutionService) UseCase[GetExecutionRequest, *GetExecutionResult] {
	return useCaseFunc[GetExecutionRequest, *GetExecutionResult](
		func(_ context.Context, req GetExecutionRequest) (*GetExecutionResult, error) {
			snapshot, err := executions.Get(req.ID)
			if err != nil {
				return nil, schedulerError(req.ID, err)
			}
			execution := executionOf(snapshot)
			return &execution, nil
		})
}

type ListFeaturesRequest struct {
	ExecutionID string
	PageRequest
}

type ListFeaturesResult = Page[Feature]

func newListFeaturesUseCase(executions service.ExecutionService) UseCase[ListFeaturesRequest, *ListFeaturesResult] {
	return useCaseFunc[ListFeaturesRequest, *ListFeaturesResult](
		func(_ context.Context, req ListFeaturesRequest) (*ListFeaturesResult, error) {
			var (
				all     []Feature
				eventID string
			)
			err := executions.View(req.ExecutionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
				all, eventID = make([]Feature, 0, len(run.Features)), snapshot.EventID
				for _, f := range run.Features {
					all = append(all, featureOf(f))
				}
			})
			if err != nil {
				return nil, schedulerError(req.ExecutionID, err)
			}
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

// newListScenariosUseCase filters by FeatureID and State; an empty one does not filter.
func newListScenariosUseCase(executions service.ExecutionService) UseCase[ListScenariosRequest, *ListScenariosResult] {
	return useCaseFunc[ListScenariosRequest, *ListScenariosResult](
		func(_ context.Context, req ListScenariosRequest) (*ListScenariosResult, error) {
			if req.State != "" && !slices.Contains(service.ScenarioStates, service.State(req.State)) {
				return nil, notAState("the list cannot be filtered")
			}
			var (
				all     []Scenario
				eventID string
			)
			err := executions.View(req.ExecutionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
				eventID = snapshot.EventID
				for s := range run.Scenarios() {
					if (req.FeatureID == "" || s.FeatureID == req.FeatureID) && (req.State == "" || string(s.State) == req.State) {
						all = append(all, scenarioOf(s, false))
					}
				}
			})
			if err != nil {
				return nil, schedulerError(req.ExecutionID, err)
			}
			return newPage(all, req.PageRequest, eventID), nil
		})
}

type GetScenarioRequest struct {
	ExecutionID, ScenarioID string
}

// GetScenarioResult is the full form, with step and engine.
type GetScenarioResult = Scenario

func newGetScenarioUseCase(executions service.ExecutionService) UseCase[GetScenarioRequest, *GetScenarioResult] {
	return useCaseFunc[GetScenarioRequest, *GetScenarioResult](
		func(_ context.Context, req GetScenarioRequest) (*GetScenarioResult, error) {
			var scenario *Scenario
			err := executions.View(req.ExecutionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
				if s := run.Scenario(req.ScenarioID); s != nil {
					out := scenarioOf(s, true)
					out.EventID = snapshot.EventID
					scenario = &out
				}
			})
			if err != nil {
				return nil, schedulerError(req.ExecutionID, err)
			}
			if scenario == nil {
				return nil, notFound("scenario", req.ScenarioID)
			}
			return scenario, nil
		})
}

func notAState(reason string) *Error {
	return invalidRequest(reason, []FieldError{{Field: "state", Code: CodeInvalidRequest, Reason: "not a state"}}, nil)
}

// scenarioFile reads name in the scenario's report folder, after the View returned. The state is a copy.
func scenarioFile(executions service.ExecutionService, executionID, scenarioID, name string) ([][]byte, service.ScenarioState, error) {
	var (
		scenario service.ScenarioState
		dir      string
		found    bool
	)
	err := executions.View(executionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
		s := run.Scenario(scenarioID)
		if s == nil {
			return
		}
		scenario, found = *s, true
		scenario.Steps = slices.Clone(s.Steps)
		dir = filepath.Join(snapshot.ReportDirectory, filepath.FromSlash(s.Directory))
	})
	if err != nil {
		return nil, service.ScenarioState{}, schedulerError(executionID, err)
	}
	if !found {
		return nil, service.ScenarioState{}, notFound("scenario", scenarioID)
	}
	lines, err := readCompleteLines(filepath.Join(dir, name))
	if err != nil {
		return nil, service.ScenarioState{}, fmt.Errorf("read scenario: %w", err)
	}
	return lines, scenario, nil
}
