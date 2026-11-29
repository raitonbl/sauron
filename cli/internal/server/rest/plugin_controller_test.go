package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func pluginRouteCases(t *testing.T) []routeCase {
	t.Helper()
	plugins := sample[[]usecase.Plugin](t, "plugin.json")
	for i := range plugins {
		plugins[i].Setting = withSensitiveValues(plugins[i].Setting)
	}
	return []routeCase{
		{
			name: "plugin", method: http.MethodGet, target: BasePath + "/plugin?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListPlugins.On("Execute", mock.Anything, usecase.ListPluginsRequest{PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Plugin]{Items: plugins, Total: len(plugins)}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("plugin.json"),
		},
	}
}

func TestPluginController(t *testing.T) {
	runRoutes(t, pluginRouteCases(t))
}
