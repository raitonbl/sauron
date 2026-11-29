package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func featureRouteCases(t *testing.T) []routeCase {
	t.Helper()
	features := sample[[]usecase.Feature](t, "feature-list.json")
	return []routeCase{
		{
			name: "feature list", method: http.MethodGet, target: executionPath + "/feature?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListFeatures.On("Execute", mock.Anything, usecase.ListFeaturesRequest{ExecutionID: executionID, PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Feature]{Items: features, Total: len(features), EventID: eventID}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("feature-list.json"),
		},
	}
}

func TestFeatureController(t *testing.T) {
	runRoutes(t, featureRouteCases(t))
}
