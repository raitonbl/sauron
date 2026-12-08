package github

import (
	"net/http"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// Answers each update of TARGET with 204, checking the values sent, in order.
func expectVariableUpdates(t *testing.T, f *mockedGitHub, values ...string) {
	f.respond("PATCH", "/actions/variables/TARGET", func(r *http.Request) (*http.Response, error) {
		var body gh.ActionsUpdateVariableRequest
		decode(t, r, &body)
		require.NotEmpty(t, values, "no more updates expected")
		assert.Equal(t, values[0], body.GetValue())
		values = values[1:]
		return jsonResponse(http.StatusNoContent, nil)(r)
	})
}

func TestEngineProjectHasVariables(t *testing.T) {
	target := []service.Variable{{Name: "TARGET", Value: "staging"}}
	tests := []struct {
		name    string
		setup   func(t *testing.T, f *mockedGitHub)
		wantErr string
	}{
		{
			name: "a variable the repository lacks is created, and deleted by the cleanup",
			setup: func(t *testing.T, f *mockedGitHub) {
				f.paged("/actions/variables", "variables", []map[string]any{{"name": "OTHER", "value": "x"}})
				f.respond("POST", "/actions/variables", func(r *http.Request) (*http.Response, error) {
					var body gh.ActionsCreateVariableRequest
					decode(t, r, &body)
					assert.Equal(t, gh.ActionsCreateVariableRequest{Name: "TARGET", Value: "staging"}, body)
					return jsonResponse(http.StatusCreated, nil)(r)
				})
				f.on("DELETE", "/actions/variables/TARGET", http.StatusNoContent, nil)
			},
		},
		{
			name: "a variable the repository has is updated, and restored by the cleanup",
			setup: func(t *testing.T, f *mockedGitHub) {
				f.paged("/actions/variables", "variables", []map[string]any{{"name": "OTHER"}}, []map[string]any{{"name": "TARGET", "value": "prod"}})
				expectVariableUpdates(t, f, "staging", "prod")
			},
		},
		{
			name: "the variables cannot be listed",
			setup: func(_ *testing.T, f *mockedGitHub) {
				f.on("GET", "/actions/variables", http.StatusInternalServerError, failure)
			},
			wantErr: "github: repository variables",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, f := newEngine(t)
			tt.setup(t, f)

			// Act
			_, err := api.ProjectHasVariables(t.Context(), target)
			cleanupErr := api.Cleanup(t.Context(), lifecycle.UndoOptions{})

			// Assert
			require.NoError(t, cleanupErr)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
