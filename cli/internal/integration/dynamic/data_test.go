package dynamic

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

func TestData(t *testing.T) {
	at := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	full := RunContext{
		Parameters:    map[string]string{"version": "1.2.3"},
		Configuration: map[string]any{"execution": map[string]any{"concurrency": 1}},
		Repository:    Repository{Kind: "gitlab", URL: "https://gitlab.local"},
		Engine:        Engine{Name: "argo-prod", Kind: "argo-workflows", URL: "https://argo.local", Namespace: "ci"},
	}
	tests := []struct {
		name   string
		rc     RunContext
		writes func(*state.State)
		want   map[string]any
	}{
		{
			name:   "before any action",
			rc:     RunContext{Engine: Engine{Name: "gitlab-ci", Kind: "gitlab"}},
			writes: func(*state.State) {},
			want: map[string]any{
				"Parameters":    map[string]any{},
				"Configuration": map[string]any{},
				"Config":        map[string]any{},
				"Repository":    map[string]any{"Kind": "", "URL": ""},
				"Engine":        map[string]any{"Name": "gitlab-ci", "Kind": "gitlab", "URL": ""},
				"Execution":     map[string]any{"Values": map[string]any{}},
				"Values":        map[string]any{},
			},
		},
		{
			name: "every namespace",
			rc:   full,
			writes: func(s *state.State) {
				_ = s.WithGitRef(scenario.GitRef{
					Branch: "release/1", SHA: "0123456789abcdef", Event: scenario.EventMergeRequest, At: at,
					MergeRequest: scenario.MergeRequest{ID: 4, URL: "https://gitlab.local/mr/4"},
				})
				_ = s.WithWorkflow(scenario.Workflow{ID: "42", URL: "https://gitlab.local/p/42"})
				_ = s.Set("limit", 5*time.Minute)
				_ = s.Set("tags", []string{"a", "b"})
			},
			want: map[string]any{
				"Parameters":    map[string]any{"version": "1.2.3"},
				"Configuration": full.Configuration,
				"Config":        full.Configuration,
				"Repository":    map[string]any{"Kind": "gitlab", "URL": "https://gitlab.local"},
				"Engine":        map[string]any{"Name": "argo-prod", "Kind": "argo-workflows", "URL": "https://argo.local", "Namespace": "ci"},
				"Git": map[string]any{
					"Branch": "release/1",
					"Commit": map[string]any{"SHA": "0123456789abcdef", "ShortSHA": "01234567"},
					"Event":  "merge_request",
					"At":     "2026-11-22T10:00:00Z",
				},
				"MergeRequest": map[string]any{"ID": int64(4), "URL": "https://gitlab.local/mr/4"},
				"Workflow":     map[string]any{"ID": "42", "URL": "https://gitlab.local/p/42"},
				"Execution":    map[string]any{"Values": map[string]any{"limit": "5m0s", "tags": "a, b"}},
				"Values":       map[string]any{"limit": "5m0s", "tags": "a, b"},
			},
		},
		{
			name: "a branch the context named, before a commit",
			rc:   RunContext{},
			writes: func(s *state.State) {
				_ = s.WithGitRef(scenario.GitRef{Branch: "main"})
			},
			want: map[string]any{
				"Parameters":    map[string]any{},
				"Configuration": map[string]any{},
				"Config":        map[string]any{},
				"Repository":    map[string]any{"Kind": "", "URL": ""},
				"Engine":        map[string]any{"Name": "", "Kind": "", "URL": ""},
				"Git":           map[string]any{"Branch": "main"},
				"Execution":     map[string]any{"Values": map[string]any{}},
				"Values":        map[string]any{},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := state.New()
			require.NoError(t, s.Open())
			tt.writes(s)
			s.Seal()

			// Act
			got, err := data(s, tt.rc)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
