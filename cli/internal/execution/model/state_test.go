package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestStateWords(t *testing.T) {
	tests := []struct {
		got  string
		want string
	}{
		{got: string(ExecutionStateStarting), want: "STARTING"},
		{got: string(ExecutionStateRunning), want: "RUNNING"},
		{got: string(ExecutionStateCancelling), want: "CANCELLING"},
		{got: string(ExecutionStateComplete), want: "COMPLETE"},
		{got: string(ExecutionStateFailed), want: "FAILED"},
		{got: string(ExecutionStateErrored), want: "ERRORED"},
		{got: string(ExecutionStateStopped), want: "STOPPED"},
		{got: string(ExecutionErrorCodeInterrupted), want: "INTERRUPTED"},
		{got: string(ExecutionErrorCodeNotStarted), want: "NOT_STARTED"},
		{got: string(ExecutionErrorCodeProject), want: "PROJECT"},
		{got: string(ExecutionErrorCodeInternal), want: "INTERNAL"},
		{got: string(StatePending), want: "PENDING"},
		{got: string(StateRunning), want: "RUNNING"},
		{got: string(StatePassed), want: "PASSED"},
		{got: string(StateFailed), want: "FAILED"},
		{got: string(StateErrored), want: "ERRORED"},
		{got: string(StateSkipped), want: "SKIPPED"},
		{got: string(StateCancelled), want: "CANCELLED"},
		{got: string(OutcomePassed), want: "PASSED"},
		{got: string(OutcomeFailed), want: "FAILED"},
		{got: string(OutcomeErrored), want: "ERRORED"},
		{got: string(OutcomeSkipped), want: "SKIPPED"},
		{got: string(OutcomeCancelled), want: "CANCELLED"},
		{got: string(OutcomeReasonUndefined), want: "UNDEFINED"},
		{got: string(OutcomeReasonTimedOut), want: "TIMED-OUT"},
		{got: string(OutcomeReasonNoSteps), want: "NO-STEPS"},
		{got: string(OutcomeReasonDrained), want: "DRAINED"},
		{got: string(StepStatusPassed), want: "PASSED"},
		{got: string(StepStatusFailed), want: "FAILED"},
		{got: string(StepStatusErrored), want: "ERRORED"},
		{got: string(StepStatusSkipped), want: "SKIPPED"},
		{got: string(StepStatusCancelled), want: "CANCELLED"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			// Assert
			assert.Equal(t, tt.want, tt.got)
		})
	}
}

func TestScenarioCountMove(t *testing.T) {
	tests := []struct {
		name      string
		moves     [][2]State
		want      ScenarioCount
		wantTotal int
		wantYAML  string
	}{
		{
			name:      "two pending, one runs and is cancelled",
			moves:     [][2]State{{"", StatePending}, {"", StatePending}, {StatePending, StateRunning}, {StateRunning, StateCancelled}},
			want:      ScenarioCount{Pending: 1, Cancelled: 1},
			wantTotal: 2,
			wantYAML:  "PENDING: 1\nRUNNING: 0\nPASSED: 0\nFAILED: 0\nERRORED: 0\nSKIPPED: 0\nCANCELLED: 1\n",
		},
		{
			name:      "a word no scenario holds is ignored",
			moves:     [][2]State{{"", State("STARTING")}, {"", StatePassed}, {State("CANCELLING"), StateFailed}},
			want:      ScenarioCount{Passed: 1, Failed: 1},
			wantTotal: 2,
			wantYAML:  "PENDING: 0\nRUNNING: 0\nPASSED: 1\nFAILED: 1\nERRORED: 0\nSKIPPED: 0\nCANCELLED: 0\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var c ScenarioCount

			// Act
			for _, m := range tt.moves {
				c.move(m[0], m[1])
			}
			out, err := yaml.Marshal(c)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, c)
			assert.Equal(t, tt.wantTotal, c.Total())
			assert.Equal(t, tt.wantYAML, string(out))
		})
	}
}

func TestExecutionStateFinished(t *testing.T) {
	tests := []struct {
		state ExecutionState
		want  bool
	}{
		{state: ""},
		{state: ExecutionStateStarting},
		{state: ExecutionStateRunning},
		{state: ExecutionStateCancelling},
		{state: ExecutionStateComplete, want: true},
		{state: ExecutionStateFailed, want: true},
		{state: ExecutionStateErrored, want: true},
		{state: ExecutionStateStopped, want: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			// Act
			got := tt.state.Finished()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStateFinished(t *testing.T) {
	tests := []struct {
		state State
		want  bool
	}{
		{state: ""},
		{state: StatePending},
		{state: StateRunning},
		{state: StatePassed, want: true},
		{state: StateFailed, want: true},
		{state: StateErrored, want: true},
		{state: StateSkipped, want: true},
		{state: StateCancelled, want: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			// Act
			got := tt.state.Finished()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStateLists(t *testing.T) {
	// Assert
	assert.Equal(t, []ExecutionState{ExecutionStateStarting, ExecutionStateRunning, ExecutionStateCancelling, ExecutionStateComplete, ExecutionStateFailed, ExecutionStateErrored, ExecutionStateStopped}, ExecutionStates)
	assert.Equal(t, []State{StatePending, StateRunning, StatePassed, StateFailed, StateErrored, StateSkipped, StateCancelled}, ScenarioStates)
}
