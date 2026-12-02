package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

type infoController struct {
	get appusecase.UseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]
}

func newInfoController(get appusecase.UseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]) *infoController {
	return &infoController{get: get}
}

func (ctl *infoController) Bind(g *gin.RouterGroup, _ *validator.Validate) {
	g.GET("/info", handle(ctl.get, emptyRequest[consoleusecase.GetInfoRequest], respondJSON[*consoleusecase.GetInfoResult](http.StatusOK, nil)))
}
