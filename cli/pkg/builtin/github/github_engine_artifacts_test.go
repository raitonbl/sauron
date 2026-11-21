package github

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
)

func TestEngineWorkflowShouldHaveTheArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		want    []string
		wantErr error
	}{
		{name: "every artifact", status: "completed", want: []string{"report", "coverage"}},
		{name: "a missing artifact", status: "completed", want: []string{"report", "sbom"}, wantErr: ErrNotMet},
		{name: "the run never finishes", status: "in_progress", want: []string{"report"}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": tt.status, "conclusion": "success"})
				f.on("GET", "/actions/runs/901/artifacts", http.StatusOK, map[string]any{"artifacts": []map[string]any{{"name": "report"}, {"name": "coverage"}}})
				rows := [][]string{{"artifact"}}
				for _, a := range tt.want {
					rows = append(rows, []string{a})
				}

				// Act
				err := e.WorkflowShouldHaveTheArtifacts(ctx, gherkinTable(rows...))

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineWorkflowShouldHaveTheArtifactsRejectsATable(t *testing.T) {
	// Arrange
	e, _ := newWorkflowEngine(t)

	// Act
	err := e.WorkflowShouldHaveTheArtifacts(t.Context(), gherkinTable([]string{"name"}, []string{"report"}))

	// Assert
	require.ErrorIs(t, err, table.ErrInvalid)
}

func TestEngineJobArtifactsAreUnsupported(t *testing.T) {
	tests := []struct {
		name  string
		check func(*Engine) error
	}{
		{"an artifact", func(e *Engine) error { return e.JobShouldHaveAnArtifact(t.Context(), "build", "report") }},
		{"the artifacts", func(e *Engine) error {
			return e.JobShouldHaveTheArtifacts(t.Context(), "build", gherkinTable([]string{"artifact"}, []string{"report"}))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newWorkflowEngine(t)

			// Act
			err := tt.check(e)

			// Assert
			require.ErrorIs(t, err, ErrUnsupported)
		})
	}
}

func TestEngineWorkflowShouldHaveAnArtifact(t *testing.T) {
	tests := []struct {
		name     string
		artifact string
		status   int
		wantErr  error
		wantText string
	}{
		{name: "an artifact of the run", artifact: "report", status: http.StatusOK},
		{name: "a missing artifact", artifact: "sbom", status: http.StatusOK, wantErr: ErrNotMet},
		{name: "GitHub fails", artifact: "report", status: http.StatusInternalServerError, wantText: "artifacts of run 901"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
				f.on("GET", "/actions/runs/901/artifacts", tt.status, map[string]any{"artifacts": []map[string]any{{"name": "report"}}})

				// Act
				err := e.WorkflowShouldHaveAnArtifact(ctx, tt.artifact)

				// Assert
				if tt.wantText != "" {
					require.ErrorContains(t, err, tt.wantText)
					return
				}
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}
