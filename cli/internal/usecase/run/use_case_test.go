package run

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

// fakeOrchestrator records the plan it was given and answers with result and err.
type fakeOrchestrator struct {
	plan   orchestrator.Plan
	result *orchestrator.Result
	err    error
}

func (f *fakeOrchestrator) Run(_ context.Context, plan orchestrator.Plan) (*orchestrator.Result, error) {
	f.plan = plan
	return f.result, f.err
}

func TestUseCaseRun(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name    string
		orch    *fakeOrchestrator
		wantErr error
	}{
		{name: "hands the request to the orchestrator", orch: &fakeOrchestrator{result: &orchestrator.Result{}}},
		{name: "wraps the orchestrator's error", orch: &fakeOrchestrator{err: errBoom}, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewUseCase(tt.orch).Execute(t.Context(), Request{Paths: []string{"books/smoke"}, LogDir: "out"})

			assert.Equal(t, orchestrator.Plan{Paths: []string{"books/smoke"}, LogDir: "out"}, tt.orch.plan)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Same(t, tt.orch.result, got)
		})
	}
}
