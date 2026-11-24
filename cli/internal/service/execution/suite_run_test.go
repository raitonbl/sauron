package execution

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// TestRecord covers the outcomes a step-less feature cannot reach through Run:
// a passing scenario and a pending step.
func TestRecord(t *testing.T) {
	tests := []struct {
		name      string
		undefined string
		err       error
		want      service.Outcome
		wantErr   []error
	}{
		{name: "no error passes", want: service.OutcomePassed},
		{name: "an undefined step names the step", undefined: "a", err: fmt.Errorf("%w: a", godog.ErrUndefined), want: service.OutcomeErrored, wantErr: []error{service.ErrNotImplemented}},
		{name: "an undefined step keeps the errors joined to it", undefined: "a", err: fmt.Errorf("after scenario hook failed: %w", errors.Join(errHook, fmt.Errorf("%w: a", godog.ErrUndefined))), want: service.OutcomeErrored, wantErr: []error{service.ErrNotImplemented, errHook}},
		{name: "undefined without the step's text", err: godog.ErrUndefined, want: service.OutcomeErrored, wantErr: []error{godog.ErrUndefined}},
		{name: "pending", err: godog.ErrPending, want: service.OutcomeErrored, wantErr: []error{godog.ErrPending}},
		{name: "setup", err: errSetup, want: service.OutcomeErrored, wantErr: []error{errSetup}},
		{name: "a cancelled run skips", err: errSkipped, want: service.OutcomeSkipped, wantErr: []error{errSkipped}},
		{name: "any other error fails", err: errBoom, want: service.OutcomeFailed, wantErr: []error{errBoom}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newSuiteRun(suite{})

			// Act
			r.record(service.Scenario{}, tt.undefined, tt.err)

			// Assert
			require.Len(t, r.results, 1)
			assert.Equal(t, tt.want, r.results[0].Outcome)
			if tt.wantErr == nil {
				assert.NoError(t, r.results[0].Err)
			}
			for _, e := range tt.wantErr {
				assert.ErrorIs(t, r.results[0].Err, e)
			}
		})
	}
}
