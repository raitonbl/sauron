package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func newInfoController(get appusecase.UseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]) controllerFunc {
	return func(g *gin.RouterGroup, _ *validator.Validate) {
		g.GET("/info", handle(get, emptyRequest[consoleusecase.GetInfoRequest], respondJSON))
	}
}
