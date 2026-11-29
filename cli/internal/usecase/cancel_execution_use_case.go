package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type CancelExecutionRequest struct {
	ID    string         `json:"-"`
	State ExecutionState `json:"state"`
}

type CancelExecutionResult = Execution

// NewCancelExecutionUseCase looks the execution up before it reads the body, so an unknown id is answered
// before a state that cannot be set.
func NewCancelExecutionUseCase(executions service.ExecutionService) UseCase[CancelExecutionRequest, *CancelExecutionResult] {
	return UseCaseFunc[CancelExecutionRequest, *CancelExecutionResult](
		func(_ context.Context, req CancelExecutionRequest) (*CancelExecutionResult, error) {
			if _, err := executions.Get(req.ID); err != nil {
				return nil, schedulerError(req.ID, err)
			}
			if req.State != service.StateCancelling {
				return nil, invalidRequest("the execution cannot be changed",
					[]FieldError{{Field: "state", Code: CodeInvalidStateTransition, Reason: "only CANCELLING can be set"}}, nil)
			}
			snapshot, err := executions.Cancel(req.ID)
			if err != nil {
				return nil, schedulerError(req.ID, err)
			}
			execution := executionOf(snapshot)
			return &execution, nil
		})
}
