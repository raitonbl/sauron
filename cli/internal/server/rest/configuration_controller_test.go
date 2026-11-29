package rest

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func configurationRouteCases(t *testing.T) []routeCase {
	t.Helper()
	entries := withSensitiveValues(sample[[]usecase.Entry](t, "configuration.json"))
	return []routeCase{
		{
			name: "configuration", method: http.MethodGet, target: BasePath + "/configuration?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.GetConfiguration.On("Execute", mock.Anything, usecase.GetConfigurationRequest{PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Entry]{Items: entries, Total: 12}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "12", "X-Result-Count": fmt.Sprint(len(entries))},
			assertBody: goldenBody("configuration.json"),
		},
		{
			name: "configuration, bad paging", method: http.MethodGet, target: BasePath + "/configuration?limit=0&offset=x",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(
				fieldError("offset", usecase.CodeInvalidRequest, "must be a whole number"),
				fieldError("limit", usecase.CodeInvalidRequest, "must be at least 1"),
			),
		},
	}
}

func TestConfigurationController(t *testing.T) {
	runRoutes(t, configurationRouteCases(t))
}
