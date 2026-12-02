package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

type repositoryController struct {
	browse appusecase.UseCase[projectusecase.BrowseRepositoryRequest, *projectusecase.BrowseRepositoryResult]
}

func newRepositoryController(browse appusecase.UseCase[projectusecase.BrowseRepositoryRequest, *projectusecase.BrowseRepositoryResult]) *repositoryController {
	return &repositoryController{browse: browse}
}

// POST, not GET: it runs git against a URI, and a JSON body cannot be a simple cross-origin request.
func (ctl *repositoryController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.POST("/repository/tree", handle(ctl.browse, bindBody(v, func(_ *gin.Context, b browseRepositoryRequest) projectusecase.BrowseRepositoryRequest {
		return projectusecase.BrowseRepositoryRequest(b)
	}), respondJSON[*projectusecase.BrowseRepositoryResult](http.StatusOK, nil)))
}
