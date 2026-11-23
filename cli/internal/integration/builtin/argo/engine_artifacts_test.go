package argo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
)

// withArtifacts gives o the artifacts names.
func withArtifacts(names ...string) *Outputs {
	o := &Outputs{}
	for _, n := range names {
		o.Artifacts = append(o.Artifacts, Artifact{Name: n})
	}
	return o
}

func TestEngineWorkflowShouldHaveArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		check   func(context.Context, *Engine) error
		phase   string
		wantErr error
	}{
		{name: "an artifact", phase: "Succeeded", check: func(ctx context.Context, e *Engine) error { return e.WorkflowShouldHaveAnArtifact(ctx, "report") }},
		{name: "a missing artifact", phase: "Succeeded", check: func(ctx context.Context, e *Engine) error { return e.WorkflowShouldHaveAnArtifact(ctx, "sbom") }, wantErr: expect.ErrNotMet},
		{name: "the artifacts", phase: "Failed", check: func(ctx context.Context, e *Engine) error {
			return e.WorkflowShouldHaveTheArtifacts(ctx, []string{"report", "coverage"})
		}},
		{name: "a workflow that never finishes", phase: "Running", check: func(ctx context.Context, e *Engine) error { return e.WorkflowShouldHaveAnArtifact(ctx, "report") }, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, c := newWorkflowEngine(t)
				w := wf(tt.phase)
				w.Status.Outputs = withArtifacts("report", "coverage")
				c.On("Workflow", mock.Anything, testWorkflow).Return(w, nil)

				// Act
				err := tt.check(ctx, e)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobShouldHaveArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		check   func(context.Context, *Engine) error
		wantErr error
	}{
		{name: "an artifact", check: func(ctx context.Context, e *Engine) error { return e.JobShouldHaveAnArtifact(ctx, "build", "dist") }},
		{name: "a missing artifact", check: func(ctx context.Context, e *Engine) error { return e.JobShouldHaveAnArtifact(ctx, "build", "sbom") }, wantErr: expect.ErrNotMet},
		{name: "the artifacts", check: func(ctx context.Context, e *Engine) error {
			return e.JobShouldHaveTheArtifacts(ctx, "build", []string{"dist"})
		}},
		{name: "a step with no outputs", check: func(ctx context.Context, e *Engine) error { return e.JobShouldHaveAnArtifact(ctx, "test", "dist") }, wantErr: expect.ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, c := newWorkflowEngine(t)
				build := pod("b", "build", "Succeeded")
				build.Outputs = withArtifacts("dist")
				c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Succeeded", build, pod("t", "test", "Succeeded")), nil)

				// Act
				err := tt.check(ctx, e)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineArtifactsFailToRead(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, c := newWorkflowEngine(t)
		c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Succeeded", pod("b", "build", "Succeeded")), nil).Once()
		c.On("Workflow", mock.Anything, testWorkflow).Return(nil, errArgo)

		// Act
		err := e.JobShouldHaveAnArtifact(ctx, "build", "dist")

		// Assert
		require.ErrorIs(t, err, errArgo)
	})
}

func TestEngineArtifactSourceIsUnsupported(t *testing.T) {
	tests := []struct {
		name  string
		fetch func(*Engine) error
	}{
		{"a workflow artifact", func(e *Engine) error {
			_, err := e.WorkflowArtifact(t.Context(), "report")
			return err
		}},
		{"a job artifact", func(e *Engine) error {
			_, err := e.JobArtifact(t.Context(), "build", "dist/app.zip")
			return err
		}},
		{"a job's artifacts", func(e *Engine) error {
			_, err := e.JobArtifacts(t.Context(), "build")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newWorkflowEngine(t)

			// Act
			err := tt.fetch(e)

			// Assert
			require.ErrorIs(t, err, ErrUnsupported)
		})
	}
}
