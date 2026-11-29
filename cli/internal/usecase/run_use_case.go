package usecase

import (
	"context"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type RunRequest struct {
	Path      string
	ReportDir string
	// Events is the bus the run publishes on; nil: the runner makes one.
	Events *event.Bus[service.Event]
	// Drain may be nil.
	Drain <-chan struct{}
}

type RunResult = service.ExecutionResult

type runUseCase struct {
	executions service.Runner
}

func NewRunUseCase(executions service.Runner) UseCase[RunRequest, *RunResult] {
	return &runUseCase{executions: executions}
}

// Execute returns what ran together with the run's error.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	plan := service.ExecutionPlan{Path: req.Path, ReportDir: req.ReportDir, Events: req.Events, Drain: req.Drain}
	result, err := u.executions.Run(ctx, plan)
	if err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
}
