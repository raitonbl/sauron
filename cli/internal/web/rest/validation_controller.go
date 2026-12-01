package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type validationController struct {
	validate usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult]
}

func newValidationController(validate usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult]) *validationController {
	return &validationController{validate: validate}
}

func (ctl *validationController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.POST("/validation", handle(ctl.validate, bindBody(v, func(_ *gin.Context, b validateRequest) usecase.ValidateRequest {
		return usecase.ValidateRequest{Collection: b.Collection}
	}), respondJSON[*usecase.ValidateResult](http.StatusOK, nil)))
}
