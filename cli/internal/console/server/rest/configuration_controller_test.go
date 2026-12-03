package rest

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func configurationRouteCases(t *testing.T) []routeCase {
	t.Helper()
	entries := withSensitiveValues(sample[[]appusecase.SettingEntry](t, "configuration.json"))
	return []routeCase{
		{
			name: "configuration", method: http.MethodGet, target: BasePath + "/configuration?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.GetConfiguration.On("Execute", mock.Anything, consoleusecase.GetConfigurationRequest{Offset: 1, Limit: 1}).
					Return(&appusecase.Page[appusecase.SettingEntry]{Items: entries, Total: 12}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "12", "X-Result-Count": fmt.Sprint(len(entries))},
			assertBody: goldenBody("configuration.json"),
		},
		{
			name: "configuration, bad paging", method: http.MethodGet, target: BasePath + "/configuration?limit=0&offset=x",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(
				fieldError("offset", appusecase.CodeInvalidRequest, "must be a whole number"),
				fieldError("limit", appusecase.CodeInvalidRequest, "must be at least 1"),
			),
		},
	}
}

func TestConfigurationController(t *testing.T) {
	runRoutes(t, configurationRouteCases(t))
}
