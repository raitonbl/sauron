package rest

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

const BasePath = "/api/v1"

type controller interface {
	Bind(g *gin.RouterGroup, v *validator.Validate)
}

// Builds a controller of one route from a function; one with helper methods is a struct.
type controllerFunc func(g *gin.RouterGroup, v *validator.Validate)

func (f controllerFunc) Bind(g *gin.RouterGroup, v *validator.Validate) { f(g, v) }

type API struct {
	controllers []controller
	validate    *validator.Validate
}

func newAPI(in struct {
	fx.In
	Controllers []controller `group:"controllers"`
}) *API {
	return &API{controllers: in.Controllers, validate: newValidator()}
}

func (a *API) Bind(g *gin.RouterGroup) {
	for _, c := range a.controllers {
		c.Bind(g, a.validate)
	}
}

// Answers a path under /api/ with a JSON 404, so that an API path never falls to the web app.
func (a *API) NoRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path != "/api" && !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		fail(c, &appusecase.Error{Kind: appusecase.ErrorKindNotFound, Code: appusecase.CodeNotFound, Reason: "no resource has this path"})
	}
}
