package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func infoRouteCases(t *testing.T) []routeCase {
	t.Helper()
	info := sample[consoleusecase.Info](t, "info.json")
	return []routeCase{
		{
			name: "info", method: http.MethodGet, target: BasePath + "/info",
			arrange: func(m *fixtureMocks) {
				m.GetInfo.On("Execute", mock.Anything, consoleusecase.GetInfoRequest{}).Return(&info, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/json"}, assertBody: goldenBody("info.json"),
		},
	}
}

func TestInfoController(t *testing.T) {
	runRoutes(t, infoRouteCases(t))
}
