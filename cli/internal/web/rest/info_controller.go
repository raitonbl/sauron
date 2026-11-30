package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type infoController struct {
	get usecase.UseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]
}

func newInfoController(get usecase.UseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]) *infoController {
	return &infoController{get: get}
}

func (ctl *infoController) Bind(g *gin.RouterGroup, _ *validator.Validate) {
	g.GET("/info", handle(ctl.get, emptyRequest[usecase.GetInfoRequest], respondJSON[*usecase.GetInfoResult](http.StatusOK, nil)))
}
