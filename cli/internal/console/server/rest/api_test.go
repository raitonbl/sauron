package rest

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func apiRouteCases(t *testing.T) []routeCase {
	t.Helper()
	notFoundPath := jsonBody(`{"code":"NOT_FOUND","reason":"no resource has this path"}`)
	return []routeCase{
		{
			name: "unknown API path", method: http.MethodGet, target: BasePath + "/nope",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusNotFound, wantHeader: map[string]string{"Content-Type": "application/json"}, assertBody: notFoundPath,
		},
		{
			name: "a known path with another method", method: http.MethodPut, target: BasePath + "/info",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusNotFound, wantHeader: map[string]string{"Content-Type": "application/json"}, assertBody: notFoundPath,
		},
	}
}

func TestAPI(t *testing.T) {
	runRoutes(t, apiRouteCases(t))
}

func allRouteCases(t *testing.T) []routeCase {
	t.Helper()
	return slices.Concat(
		infoRouteCases(t), configurationRouteCases(t), pluginRouteCases(t), projectRouteCases(t), presetRouteCases(t), vocabularyRouteCases(t), validationRouteCases(t),
		executionRouteCases(t), featureRouteCases(t), scenarioRouteCases(t), apiRouteCases(t),
	)
}

func TestAPINoRoute(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		wantStatus int
		wantBody   string
		wantCalled bool
	}{
		{name: "a page path goes on", target: "/execution/01J", wantStatus: http.StatusOK, wantBody: "page", wantCalled: true},
		{name: "the root goes on", target: "/", wantStatus: http.StatusOK, wantBody: "page", wantCalled: true},
		{name: "a path that only starts like the API goes on", target: "/apis", wantStatus: http.StatusOK, wantBody: "page", wantCalled: true},
		{name: "an API path stops", target: BasePath + "/nope", wantStatus: http.StatusNotFound, wantBody: `{"code":"NOT_FOUND","reason":"no resource has this path"}`},
		{name: "the API root stops", target: "/api", wantStatus: http.StatusNotFound, wantBody: `{"code":"NOT_FOUND","reason":"no resource has this path"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, _ := newFixture(t)
			called := false
			engine := gin.New()
			engine.Use(WriteErrors(testMask))
			engine.NoRoute(api.NoRoute(), func(c *gin.Context) {
				called = true
				c.String(http.StatusOK, "page")
			})
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil)
			w := httptest.NewRecorder()

			// Act
			engine.ServeHTTP(w, r)

			// Assert
			assert.Equal(t, tt.wantCalled, called)
			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, tt.wantBody, w.Body.String())
		})
	}
}

// Fails if a view re-declares SettingEntry, if rest writes a setting by
// hand, or if the 500 path skips the mask.
func TestNoSensitiveValueInAnyResponse(t *testing.T) {
	tests := append(allRouteCases(t), routeCase{
		name: "a failure whose text holds a secret", method: http.MethodGet, target: BasePath + "/info",
		arrange: func(m *fixtureMocks) {
			m.GetInfo.On("Execute", mock.Anything, consoleusecase.GetInfoRequest{}).Return(nil, errors.New("boom "+sensitiveMarker)).Once()
		},
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, m := newFixture(t)
			tt.arrange(m)
			engine := newRESTOnlyRouter(t, api)

			// Act
			w := sendRoute(t, engine, tt)

			// Assert
			assert.NotContains(t, w.Body.String()+fmt.Sprint(w.Header()), sensitiveMarker)
		})
	}
}
