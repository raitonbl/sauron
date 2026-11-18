// Package run is the use case that runs scenarios. It knows nothing of the command
// line: it takes a Request and returns a Result. How books and feature files run is
// the orchestrator's business.
package run

import (
	"context"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

type useCase struct {
	orchestrator orchestrator.Orchestrator
}

// NewUseCase returns the run use case, which hands the request to the orchestrator.
func NewUseCase(orch orchestrator.Orchestrator) usecase.UseCase[Request, *Result] {
	return &useCase{orchestrator: orch}
}

func (u *useCase) Execute(ctx context.Context, req Request) (*Result, error) {
	result, err := u.orchestrator.Run(ctx, orchestrator.Plan{Paths: req.Paths, LogDir: req.LogDir})
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	return result, nil
}
