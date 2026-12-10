package rest

import (
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

// Fails when a controller is left out of the group: nothing else enumerates it.
func TestNewFxOption(t *testing.T) {
	// Arrange
	m := newFixtureMocks()
	var api *API
	app := fx.New(fx.NopLogger, NewFxOption(), m.options(), fx.Populate(&api))
	require.NoError(t, app.Err())
	engine := gin.New()

	// Act
	api.Bind(engine.Group(BasePath))

	// Assert
	var got []string
	for _, r := range engine.Routes() {
		got = append(got, r.Method+" "+r.Path)
	}
	slices.Sort(got)
	assert.Equal(t, []string{
		"DELETE /api/v1/execution/:id",
		"DELETE /api/v1/project/:name",
		"DELETE /api/v1/project/:name/preset/:preset",
		"GET /api/v1/configuration",
		"GET /api/v1/event",
		"GET /api/v1/execution",
		"GET /api/v1/execution/:id",
		"GET /api/v1/execution/:id/feature",
		"GET /api/v1/execution/:id/scenario",
		"GET /api/v1/execution/:id/scenario/:sid",
		"GET /api/v1/execution/:id/scenario/:sid/log",
		"GET /api/v1/execution/:id/scenario/:sid/trace",
		"GET /api/v1/info",
		"GET /api/v1/plugin",
		"GET /api/v1/project",
		"GET /api/v1/project/:name",
		"GET /api/v1/project/:name/file",
		"GET /api/v1/project/:name/parameter",
		"GET /api/v1/project/:name/preset",
		"GET /api/v1/project/:name/preset/:preset/scenario",
		"GET /api/v1/project/:name/type",
		"GET /api/v1/vocabulary",
		"PATCH /api/v1/execution/:id",
		"PATCH /api/v1/project/:name",
		"PATCH /api/v1/project/:name/preset/:preset",
		"PATCH /api/v1/project/:name/value",
		"POST /api/v1/execution",
		"POST /api/v1/project",
		"POST /api/v1/project/:name/fetch",
		"POST /api/v1/project/:name/preset",
		"POST /api/v1/repository/tree",
		"POST /api/v1/validation",
	}, got)
	assert.NoError(t, fx.ValidateApp(fx.NopLogger, NewFxOption(), m.options(), fx.Populate(&api)))
}
