package rest

import (
	"encoding/json/v2"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func TestViews(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: "01JDZ8"}}
	tests := []struct {
		name string
		view any
		want map[string]any
	}{
		{
			name: "execution",
			view: viewExecution(c, usecase.Execution{ID: "01JDZ8", State: "RUNNING"}),
			want: map[string]any{
				"id": "01JDZ8", "href": "/api/v1/execution/01JDZ8", "name": "", "path": "", "maximumConcurrency": 0.0,
				"reportDirectory": "", "state": "RUNNING", "creationDate": "0001-01-01T00:00:00Z",
				"scenarioCount": map[string]any{"WAITING": 0.0, "RUNNING": 0.0, "PASSED": 0.0, "FAILED": 0.0, "ERRORED": 0.0, "SKIPPED": 0.0, "CANCELLED": 0.0},
			},
		},
		{
			name: "scenario",
			view: viewScenario(c, usecase.Scenario{ID: "01JDZA", FeatureID: "01JDZ9", Name: "s", State: "PASSED"}),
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
			b, err := json.Marshal(tt.view, marshalOptions())

			// Assert
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(b, &got))
			assert.Equal(t, tt.want, got)
		})
	}
}
