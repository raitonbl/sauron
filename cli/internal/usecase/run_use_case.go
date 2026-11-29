package usecase

import (
	"context"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type RunRequest struct {
	// ID and Name may be empty: the run then makes its own id.
	ID        string
	Name      string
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
	plugins    service.PluginService
}

func NewRunUseCase(executions service.Runner, plugins service.PluginService) UseCase[RunRequest, *RunResult] {
	return &runUseCase{executions: executions, plugins: plugins}
}

// Execute returns what ran together with the run's error. The plugins are read on each run, once
// they have started.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	plan := service.ExecutionPlan{ID: req.ID, Name: req.Name, Path: req.Path, ReportDir: req.ReportDir, Events: req.Events, Drain: req.Drain, Plugins: u.plugins.List()}
	result, err := u.executions.Run(ctx, plan)
	if err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
}
