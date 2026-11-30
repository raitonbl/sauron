package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func collectionRouteCases(t *testing.T) []routeCase {
	t.Helper()
	collections := sample[[]usecase.Collection](t, "collection-list.json")
	return []routeCase{
		{
			name: "collection", method: http.MethodGet, target: BasePath + "/collection?offset=1&limit=3",
			arrange: func(m *fixtureMocks) {
				m.ListCollections.On("Execute", mock.Anything, usecase.ListCollectionsRequest{Offset: 1, Limit: 3}).
					Return(&usecase.Page[usecase.Collection]{Items: collections, Total: len(collections) + 1}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "4"}, assertBody: goldenBody("collection-list.json"),
		},
	}
}

func TestCollectionController(t *testing.T) {
	runRoutes(t, collectionRouteCases(t))
}
