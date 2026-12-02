package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func pluginRouteCases(t *testing.T) []routeCase {
	t.Helper()
	plugins := sample[[]executionusecase.Plugin](t, "plugin.json")
	for i := range plugins {
		plugins[i].Setting = withSensitiveValues(plugins[i].Setting)
	}
	return []routeCase{
		{
			name: "plugin", method: http.MethodGet, target: BasePath + "/plugin?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListPlugins.On("Execute", mock.Anything, executionusecase.ListPluginsRequest{Offset: 1, Limit: 1}).
					Return(&appusecase.Page[executionusecase.Plugin]{Items: plugins, Total: len(plugins)}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("plugin.json"),
		},
	}
}

func TestPluginController(t *testing.T) {
	runRoutes(t, pluginRouteCases(t))
}
