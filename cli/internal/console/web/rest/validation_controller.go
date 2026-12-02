package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func newValidationController(validate appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]) controllerFunc {
	return func(g *gin.RouterGroup, v *validator.Validate) {
		g.POST("/validation", handle(validate, bindBody(v, func(_ *gin.Context, b validateRequest) executionusecase.ValidateRequest {
			return executionusecase.ValidateRequest{Project: b.Project, Commit: b.Commit, Scenario: b.Scenario}
		}), respondJSON))
	}
}
