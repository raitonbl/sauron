package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type pluginController struct {
	list usecase.UseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]
}

func newPluginController(list usecase.UseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]) *pluginController {
	return &pluginController{list: list}
}

func (ctl *pluginController) register(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/plugin", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q pageQuery) usecase.ListPluginsRequest {
		return usecase.ListPluginsRequest{PageRequest: q.request()}
	}), respondList(identity[usecase.Plugin])))
}
