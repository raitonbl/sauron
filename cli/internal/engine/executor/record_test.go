package executor

import (
	"errors"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

// TestRecord covers the outcomes the empty vocabulary cannot reach through Execute yet:
// a passing scenario and a pending step.
func TestRecord(t *testing.T) {
	errHook := errors.New("hook failed")
	errStep := errors.New("assertion failed")
	tests := []struct {
		name    string
		state   *scenarioState
		err     error
		want    Outcome
		wantErr []error
	}{
		{name: "no error passes", want: OutcomePassed},
		{name: "an undefined step names the step", state: &scenarioState{undefined: "a"}, err: godog.ErrUndefined, want: OutcomeErrored, wantErr: []error{ErrNotImplemented}},
		{name: "an undefined step keeps the run's errors", state: &scenarioState{undefined: "a", errs: []error{errHook}}, err: godog.ErrUndefined, want: OutcomeErrored, wantErr: []error{ErrNotImplemented, errHook}},
		{name: "undefined without state", err: godog.ErrUndefined, want: OutcomeErrored, wantErr: []error{godog.ErrUndefined}},
		{name: "pending", err: godog.ErrPending, want: OutcomeErrored, wantErr: []error{godog.ErrPending}},
		{name: "setup", err: errSetup, want: OutcomeErrored, wantErr: []error{errSetup}},
		{name: "any other error fails", err: errStep, want: OutcomeFailed, wantErr: []error{errStep}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRun(Execution{})

			// Act
			r.record(language.Scenario{}, tt.state, tt.err)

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
