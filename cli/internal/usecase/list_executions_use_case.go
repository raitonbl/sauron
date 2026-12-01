package usecase

import (
	"context"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type ListExecutionsRequest struct {
	State ExecutionState
	PageRequest
}

type ListExecutionsResult = Page[Execution]

func newListExecutionsUseCase(executions service.ExecutionService) UseCase[ListExecutionsRequest, *ListExecutionsResult] {
	return newUseCase(
		func(_ context.Context, req ListExecutionsRequest) (*ListExecutionsResult, error) {
			if req.State != "" && !slices.Contains(service.ExecutionStates, req.State) {
				return nil, invalidStateFilter("the list cannot be filtered")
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
