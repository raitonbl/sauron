package rest

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

func TestResponses(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: "01JDZ8"}}
	tests := []struct {
		name     string
		response any
		want     map[string]any
	}{
		{
			name:     "execution",
			response: (&executionController{}).response(c, executionusecase.Execution{ID: "01JDZ8", State: "RUNNING"}),
			want: map[string]any{
				"id": "01JDZ8", "href": "/api/v1/execution/01JDZ8", "name": "", "path": "", "project": "", "scenario": []any{}, "maximumConcurrency": 0.0, "tags": []any{},
				"reportDirectory": "", "state": "RUNNING", "creationDate": "0001-01-01T00:00:00Z",
				"scenarioCount": map[string]any{"PENDING": 0.0, "RUNNING": 0.0, "PASSED": 0.0, "FAILED": 0.0, "ERRORED": 0.0, "SKIPPED": 0.0, "CANCELLED": 0.0},
			},
		},
		{
			name: "project item, the project's members inline",
			response: (&projectController{}).itemResponse(c, consoleusecase.ProjectItem{
				Project:                   projectusecase.Project{Name: "smoke tests", Kind: "local", Path: "/p", Tags: []string{}},
				NumberOfRunningExecutions: 1,
			}),
			want: map[string]any{
				"name": "smoke tests", "kind": "local", "path": "/p", "tags": []any{}, "numberOfFeatures": 0.0,
				"numberOfRunningExecutions": 1.0, "numberOfExecutions": 0.0, "href": "/api/v1/project/smoke%20tests",
			},
		},
		{
			name:     "scenario",
			response: (&scenarioController{}).response(c, executionusecase.Scenario{ID: "01JDZA", FeatureID: "01JDZ9", Name: "s", State: "PASSED"}),
			want: map[string]any{
				"id": "01JDZA", "href": "/api/v1/execution/01JDZ8/scenario/01JDZA", "featureId": "01JDZ9", "name": "s",
				"line": 0.0, "state": "PASSED", "stepCount": 0.0, "finishedStepCount": 0.0,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got map[string]any

			// Act
			b, err := json.Marshal(tt.response, marshalOptions())

			// Assert
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(b, &got))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPageRequest(t *testing.T) {
	type listRequest struct {
		pageRequest
	}
	tests := []struct {
		name        string
		query       string
		wantRequest appusecase.PageRequest
		wantFields  []string
	}{
		{name: "no query is all", query: ""},
		{name: "offset and limit", query: "offset=20&limit=10", wantRequest: appusecase.PageRequest{Offset: 20, Limit: 10}},
		{name: "offset=0", query: "offset=0"},
		{name: "limit=0", query: "limit=0", wantFields: []string{"limit"}},
		{name: "limit=00", query: "limit=00", wantFields: []string{"limit"}},
		{name: "limit=-1", query: "limit=-1", wantFields: []string{"limit"}},
		{name: "offset=-1", query: "offset=-1", wantFields: []string{"offset"}},
		{name: "limit=x", query: "limit=x", wantFields: []string{"limit"}},
		{name: "offset=1.5", query: "offset=1.5", wantFields: []string{"offset"}},
		{name: "a 19-digit value", query: "limit=" + strings.Repeat("9", 19), wantFields: []string{"limit"}},
		{name: "both fields bad", query: "offset=-1&limit=0", wantFields: []string{"offset", "limit"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+tt.query, nil)
			var got listRequest

			// Act
			err := queryBinding{newValidator()}.Bind(req, &got)

			// Assert
			if tt.wantFields != nil {
				e := requireUsecaseError(t, err)
				assert.Equal(t, appusecase.CodeInvalidRequest, e.Code)
				fields := make([]string, 0, len(e.Detail))
				for _, d := range e.Detail {
					assert.Equal(t, appusecase.CodeInvalidRequest, d.Code)
					fields = append(fields, d.Field)
				}
				assert.Equal(t, tt.wantFields, fields)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantRequest, got.asPageRequest())
		})
	}
}
