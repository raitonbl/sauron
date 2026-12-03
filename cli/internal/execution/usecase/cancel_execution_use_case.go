package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type CancelExecutionRequest struct {
	ID    string         `json:"-"`
	State ExecutionState `json:"state"`
}

type CancelExecutionResult = Execution

// The execution is looked up first, so an unknown id is answered before a state that cannot be set.
func newCancelExecutionUseCase(executions service.ExecutionService) appusecase.UseCase[CancelExecutionRequest, *CancelExecutionResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req CancelExecutionRequest) (*CancelExecutionResult, error) {
			if _, err := executions.Get(req.ID); err != nil {
				return nil, executionErrorOf(req.ID, err)
			}
			if req.State != model.ExecutionStateCancelling {
				return nil, invalidRequest("the execution cannot be changed",
					[]appusecase.FieldError{{Field: "state", Code: appusecase.CodeInvalidStateTransition, Reason: "only CANCELLING can be set"}}, nil)
			}
			snapshot, err := executions.Cancel(req.ID)
			if err != nil {
				return nil, executionErrorOf(req.ID, err)
			}
			execution := NewExecution(snapshot)
			return &execution, nil
		})
}
