package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type configurationController struct {
	get usecase.UseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]
}

func newConfigurationController(get usecase.UseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]) *configurationController {
	return &configurationController{get: get}
}

func (ctl *configurationController) register(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/configuration", handle(ctl.get, bindQuery(v, func(_ *gin.Context, q pageQuery) usecase.GetConfigurationRequest {
		return usecase.GetConfigurationRequest{PageRequest: q.request()}
	}), respondList(identity[usecase.Entry])))
}
