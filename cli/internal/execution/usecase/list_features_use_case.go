package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type ListFeaturesRequest struct {
	ExecutionID string
	appusecase.PageRequest
}

type ListFeaturesResult = appusecase.Page[Feature]

func newListFeaturesUseCase(executions service.ExecutionService) appusecase.UseCase[ListFeaturesRequest, *ListFeaturesResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req ListFeaturesRequest) (*ListFeaturesResult, error) {
			var (
				all     []Feature
				eventID string
			)
			err := executions.View(req.ExecutionID, func(snapshot model.ExecutionSnapshot, run *model.RunState) {
				all, eventID = make([]Feature, 0, len(run.Features)), snapshot.EventID
				for _, f := range run.Features {
					all = append(all, featureOf(f))
				}
			})
			if err != nil {
				return nil, executionErrorOf(req.ExecutionID, err)
			}
			return appusecase.NewPage(all, req.PageRequest, eventID), nil
		})
}
