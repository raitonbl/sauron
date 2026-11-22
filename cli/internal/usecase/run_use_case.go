package usecase

import (
	"context"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
)

// runUseCase runs scenarios: it takes a RunRequest and returns a RunResult. How books
// and feature files run is the orchestrator's business.
type runUseCase struct {
	orchestrator orchestrator.Orchestrator
}

// NewRunUseCase returns the run use case, which hands the request to the orchestrator.
func NewRunUseCase(orch orchestrator.Orchestrator) UseCase[RunRequest, *RunResult] {
	return &runUseCase{orchestrator: orch}
}

func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	result, err := u.orchestrator.Run(ctx, orchestrator.Plan{Paths: req.Paths, LogDir: req.LogDir})
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	return result, nil
}
