package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

type featureController struct {
	list appusecase.UseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]
}

func newFeatureController(list appusecase.UseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]) *featureController {
	return &featureController{list: list}
}

func (ctl *featureController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution/:id/feature", handle(ctl.list, bindQuery(v, func(c *gin.Context, q pageRequest) executionusecase.ListFeaturesRequest {
		return executionusecase.ListFeaturesRequest{ExecutionID: c.Param("id"), PageRequest: q.asPageRequest()}
	}), respondList(identity[executionusecase.Feature])))
}
