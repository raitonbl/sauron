package usecase

import (
	"context"
	"slices"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// An empty Project, Name or State filters nothing; an execution matches any of the states, and its name exactly.
type ListExecutionsRequest struct {
	Project string
	Name    string
	State   []ExecutionState
	appusecase.PageRequest
}

type ListExecutionsResult = appusecase.Page[Execution]

func newListExecutionsUseCase(executions service.ExecutionService) appusecase.UseCase[ListExecutionsRequest, *ListExecutionsResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req ListExecutionsRequest) (*ListExecutionsResult, error) {
			for _, state := range req.State {
				if !slices.Contains(model.ExecutionStates, state) {
					return nil, invalidStateFilter("the list cannot be filtered")
				}
			}
			snapshots, eventID := executions.List()
			all := make([]Execution, 0, len(snapshots))
			for _, s := range snapshots {
				if (req.Project == "" || s.Project == req.Project) && (req.Name == "" || s.Name == req.Name) && (len(req.State) == 0 || slices.Contains(req.State, s.State)) {
					all = append(all, NewExecution(s))
				}
			}
			return appusecase.NewPage(all, req.PageRequest, eventID), nil
		})
}
