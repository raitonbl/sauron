package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

type pluginController struct {
	list appusecase.UseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]
}

func newPluginController(list appusecase.UseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]) *pluginController {
	return &pluginController{list: list}
}

func (ctl *pluginController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/plugin", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q pageRequest) executionusecase.ListPluginsRequest {
		return executionusecase.ListPluginsRequest{PageRequest: q.asPageRequest()}
	}), respondList(identity[executionusecase.Plugin])))
}
