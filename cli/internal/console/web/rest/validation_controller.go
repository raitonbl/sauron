package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

type validationController struct {
	validate appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
}

func newValidationController(validate appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]) *validationController {
	return &validationController{validate: validate}
}

func (ctl *validationController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.POST("/validation", handle(ctl.validate, bindBody(v, func(_ *gin.Context, b validateRequest) executionusecase.ValidateRequest {
		return executionusecase.ValidateRequest{Project: b.Project, Commit: b.Commit, Scenario: b.Scenario}
	}), respondJSON[*executionusecase.ValidateResult](http.StatusOK, nil)))
}
