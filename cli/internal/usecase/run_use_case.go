package usecase

import (
	"context"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// runUseCase runs scenarios: it takes a RunRequest and returns a RunResult. How books
// and feature files run is the ExecutionService's business.
type runUseCase struct {
	executions service.ExecutionService
}

// NewRunUseCase returns the run use case, which hands the request to the ExecutionService.
func NewRunUseCase(executions service.ExecutionService) UseCase[RunRequest, *RunResult] {
	return &runUseCase{executions: executions}
}

func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	result, err := u.executions.Run(ctx, service.ExecutionPlan{Path: req.Path, LogDir: req.LogDir})
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	return result, nil
}
