package gitlab

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

func TestAdapter(t *testing.T) {
	tests := []struct {
		name string
		call func(context.Context, workflow.Adapter) error
	}{
		{name: "Capabilities", call: func(ctx context.Context, a workflow.Adapter) error { _, err := a.Capabilities(ctx); return err }},
		{name: "Submit", call: func(ctx context.Context, a workflow.Adapter) error {
			_, err := a.Submit(ctx, workflow.SubmitRequest{})
			return err
		}},
		{name: "Workflow", call: func(ctx context.Context, a workflow.Adapter) error {
			_, err := a.Workflow(ctx, "group/x", "1")
			return err
		}},
		{name: "Jobs", call: func(ctx context.Context, a workflow.Adapter) error { _, err := a.Jobs(ctx, "group/x", "1"); return err }},
		{name: "TriggerJob", call: func(ctx context.Context, a workflow.Adapter) error {
			return a.TriggerJob(ctx, workflow.TriggerJobRequest{})
		}},
		{name: "JobLog", call: func(ctx context.Context, a workflow.Adapter) error {
			_, err := a.JobLog(ctx, "group/x", "1", "build")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name+" is not implemented", func(t *testing.T) {
			// Arrange
			a := NewAdapter("https://gitlab.example.com")

			// Act
			err := tt.call(t.Context(), a)

			// Assert
			assert.ErrorIs(t, err, errNotImplemented)
		})
	}
}
