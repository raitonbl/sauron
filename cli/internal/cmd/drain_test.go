package cmd

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDrainWithActivity(t *testing.T) {
	withState := func(closed <-chan struct{}, state *ProcessState) *drain {
		return &drain{drainRequested: closed, state: state}
	}
	closedStop := func(closed <-chan struct{}) <-chan struct{} { return closed }
	tests := []struct {
		name           string
		newDrain       func(closed <-chan struct{}, state *ProcessState) *drain
		activity       Activity
		runErr         error
		wantStop       func(closed <-chan struct{}) <-chan struct{}
		wantActivityIn Activity
	}{
		{
			name:           "the default drain hands a nil channel",
			newDrain:       func(_ <-chan struct{}, state *ProcessState) *drain { return &drain{state: state} },
			activity:       Serving,
			wantStop:       func(<-chan struct{}) <-chan struct{} { return nil },
			wantActivityIn: Serving,
		},
		{
			name:           "a run is Running while it runs",
			newDrain:       withState,
			activity:       Running,
			wantStop:       closedStop,
			wantActivityIn: Running,
		},
		{
			name:           "the server is Serving while it runs",
			newDrain:       withState,
			activity:       Serving,
			wantStop:       closedStop,
			wantActivityIn: Serving,
		},
		{
			name:           "the run's error is returned",
			newDrain:       withState,
			activity:       Running,
			runErr:         errors.New("boom"),
			wantStop:       closedStop,
			wantActivityIn: Running,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			closed := make(chan struct{})
			var state ProcessState
			d := tt.newDrain(closed, &state)
			var gotStop <-chan struct{}
			var gotActivity Activity
			run := func(stop <-chan struct{}) error {
				gotStop, gotActivity = stop, state.Activity()
				return tt.runErr
			}

			// Act
			err := d.withActivity(tt.activity, run)

			// Assert
			assert.Equal(t, tt.runErr, err)
			assert.Equal(t, tt.wantStop(closed), gotStop)
			assert.Equal(t, tt.wantActivityIn, gotActivity)
			assert.Equal(t, Idle, state.Activity())
		})
	}
}

func TestDrainStepGroups(t *testing.T) {
	// Arrange
	var state ProcessState
	d := &drain{state: &state}

	// Act
	got := d.stepGroups()

	// Assert
	require.NotNil(t, got)
	assert.Same(t, state.StepGroups(), got)
}
