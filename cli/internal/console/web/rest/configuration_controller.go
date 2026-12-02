package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

type configurationController struct {
	get appusecase.UseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]
}

func newConfigurationController(get appusecase.UseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]) *configurationController {
	return &configurationController{get: get}
}

func (ctl *configurationController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/configuration", handle(ctl.get, bindQuery(v, func(_ *gin.Context, q pageRequest) consoleusecase.GetConfigurationRequest {
		return consoleusecase.GetConfigurationRequest{PageRequest: q.asPageRequest()}
	}), respondList(identity[appusecase.SettingEntry])))
}
