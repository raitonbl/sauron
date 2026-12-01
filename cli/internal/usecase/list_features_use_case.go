package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type ListFeaturesRequest struct {
	ExecutionID string
	PageRequest
}

type ListFeaturesResult = Page[Feature]

func newListFeaturesUseCase(executions service.ExecutionService) UseCase[ListFeaturesRequest, *ListFeaturesResult] {
	return newUseCase(
		func(_ context.Context, req ListFeaturesRequest) (*ListFeaturesResult, error) {
			var (
				all     []Feature
				eventID string
			)
			err := executions.View(req.ExecutionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
				all, eventID = make([]Feature, 0, len(run.Features)), snapshot.EventID
				for _, f := range run.Features {
					all = append(all, featureOf(f))
				}
			})
			if err != nil {
				return nil, executionErrorOf(req.ExecutionID, err)
			}
			return newPage(all, req.PageRequest, eventID), nil
		})
}
