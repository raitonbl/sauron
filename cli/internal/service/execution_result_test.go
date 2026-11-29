package service

import (
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestResultPassed(t *testing.T) {
	tests := []struct {
		name   string
		result *ExecutionResult
		want   bool
	}{
		{name: "no scenario", result: &ExecutionResult{}, want: true},
		{name: "every scenario passed", result: &ExecutionResult{Results: []ScenarioResult{{Outcome: OutcomePassed}, {Outcome: OutcomePassed}}}, want: true},
		{name: "one failed scenario fails the result", result: &ExecutionResult{Results: []ScenarioResult{{Outcome: OutcomePassed}, {Outcome: OutcomeErrored}}}, want: false},
		{name: "one skipped scenario fails the result", result: &ExecutionResult{Results: []ScenarioResult{{Outcome: OutcomeSkipped}}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Passed()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestScenarioResultSetupAndCleanupFailed(t *testing.T) {
	twoSteps := Scenario{Pickle: &messages.Pickle{Steps: []*messages.PickleStep{{Text: "a"}, {Text: "b"}}}}
	tests := []struct {
		name        string
		result      ScenarioResult
		wantSetup   bool
		wantCleanup bool
	}{
		{name: "errored before any step ran, started or not", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeErrored}, wantSetup: true},
		{name: "failed before any step ran", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed}, wantSetup: true},
		{name: "skipped before any step ran is no failure", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeSkipped}},
		{name: "a failed step", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed, Step: 2, StepStatus: StepStatusFailed}},
		{
			name:        "failed after the last step passed",
			result:      ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed, Step: 2, StepStatus: StepStatusPassed},
			wantCleanup: true,
		},
		{
			name:        "errored after the last step passed",
			result:      ScenarioResult{Scenario: twoSteps, Outcome: OutcomeErrored, Step: 2, StepStatus: StepStatusPassed},
			wantCleanup: true,
		},
		{name: "failed after a step before the last passed", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed, Step: 1, StepStatus: StepStatusPassed}},
		{name: "passed after its last step", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomePassed, Step: 2, StepStatus: StepStatusPassed}},
		{name: "no pickle to count its steps", result: ScenarioResult{Outcome: OutcomeFailed, Step: 2, StepStatus: StepStatusPassed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			setup, cleanup := tt.result.SetupFailed(), tt.result.CleanupFailed()

			// Assert
			assert.Equal(t, tt.wantSetup, setup, "setup")
			assert.Equal(t, tt.wantCleanup, cleanup, "cleanup")
		})
	}
}

func TestStateWords(t *testing.T) {
	tests := []struct {
		got  string
		want string
	}{
		{got: string(StateStarting), want: "STARTING"},
		{got: string(StateRunning), want: "RUNNING"},
		{got: string(StateCancelling), want: "CANCELLING"},
		{got: string(StateWaiting), want: "WAITING"},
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
			name:      "two waiting, one runs and is cancelled",
			moves:     [][2]State{{"", StateWaiting}, {"", StateWaiting}, {StateWaiting, StateRunning}, {StateRunning, StateCancelled}},
			want:      ScenarioCount{Waiting: 1, Cancelled: 1},
			wantTotal: 2,
			wantYAML:  "WAITING: 1\nRUNNING: 0\nPASSED: 0\nFAILED: 0\nERRORED: 0\nSKIPPED: 0\nCANCELLED: 1\n",
		},
		{
			name:      "a word no scenario holds is ignored",
			moves:     [][2]State{{"", StateStarting}, {"", StatePassed}, {StateCancelling, StateFailed}},
			want:      ScenarioCount{Passed: 1, Failed: 1},
			wantTotal: 2,
			wantYAML:  "WAITING: 0\nRUNNING: 0\nPASSED: 1\nFAILED: 1\nERRORED: 0\nSKIPPED: 0\nCANCELLED: 0\n",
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

func TestStateFinished(t *testing.T) {
	tests := []struct {
		state State
		want  bool
	}{
		{state: ""},
		{state: StateStarting},
		{state: StateRunning},
		{state: StateCancelling},
		{state: StateWaiting},
		{state: StatePassed, want: true},
		{state: StateFailed, want: true},
		{state: StateErrored, want: true},
		{state: StateSkipped},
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
	assert.Equal(t, []State{StateStarting, StateRunning, StateCancelling, StatePassed, StateFailed, StateErrored, StateCancelled}, ExecutionStates)
	assert.Equal(t, []State{StateWaiting, StateRunning, StatePassed, StateFailed, StateErrored, StateSkipped, StateCancelled}, ScenarioStates)
}
