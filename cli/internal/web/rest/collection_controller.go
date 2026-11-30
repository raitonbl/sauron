package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type collectionController struct {
	list usecase.UseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]
}

func newCollectionController(list usecase.UseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]) *collectionController {
	return &collectionController{list: list}
}

func (ctl *collectionController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/collection", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q pageRequest) usecase.ListCollectionsRequest {
		return usecase.ListCollectionsRequest{PageRequest: q.asPageRequest()}
	}), respondList(identity[usecase.Collection])))
}
