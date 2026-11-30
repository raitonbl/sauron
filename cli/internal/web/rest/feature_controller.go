package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type featureController struct {
	list usecase.UseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]
}

func newFeatureController(list usecase.UseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]) *featureController {
	return &featureController{list: list}
}

func (ctl *featureController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution/:id/feature", handle(ctl.list, bindQuery(v, func(c *gin.Context, q pageRequest) usecase.ListFeaturesRequest {
		return usecase.ListFeaturesRequest{ExecutionID: c.Param("id"), PageRequest: q.asPageRequest()}
	}), respondList(identity[usecase.Feature])))
}
