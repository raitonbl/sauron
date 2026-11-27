package usecase

import (
	"context"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/service"
)

type RunRequest struct {
	Path      string
	ReportDir string
	// Monitor and Drain may be nil.
	Monitor service.Monitor
	Drain   <-chan struct{}
}

type RunResult = service.ExecutionResult

type runUseCase struct {
	executions service.ExecutionService
}

func NewRunUseCase(executions service.ExecutionService) UseCase[RunRequest, *RunResult] {
	return &runUseCase{executions: executions}
}

// Execute returns what ran together with the run's error.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	result, err := u.executions.Run(ctx, service.ExecutionPlan{Path: req.Path, ReportDir: req.ReportDir, Monitor: req.Monitor, Drain: req.Drain})
	if err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
}
