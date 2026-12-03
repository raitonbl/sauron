package rest

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

// POST, not GET: it runs git against a URI, and a JSON body cannot be a simple cross-origin request.
func newRepositoryController(browse appusecase.UseCase[projectusecase.BrowseRepositoryRequest, *projectusecase.BrowseRepositoryResult]) controllerFunc {
	return func(g *gin.RouterGroup, v *validator.Validate) {
		g.POST("/repository/tree", handle(browse, bindBody(v, func(_ *gin.Context, b browseRepositoryRequest) projectusecase.BrowseRepositoryRequest {
			return projectusecase.BrowseRepositoryRequest(b)
		}), respondJSON))
	}
}
