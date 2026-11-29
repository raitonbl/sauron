package rest

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const BasePath = "/api/v1"

type controller interface {
	register(g *gin.RouterGroup, v *validator.Validate)
}

// API is every controller of the adapter; server registers it at BasePath.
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

func (a *API) Register(g *gin.RouterGroup) {
	for _, c := range a.controllers {
		c.register(g, a.validate)
	}
}

// NoRoute answers a path under /api/ with a JSON 404, so that an API path never falls to the web app.
func (a *API) NoRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path != "/api" && !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		fail(c, &usecase.Error{Kind: usecase.ErrorKindNotFound, Code: usecase.CodeNotFound, Reason: "no resource has this path"})
	}
}
