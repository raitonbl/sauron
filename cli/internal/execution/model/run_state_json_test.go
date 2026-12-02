package model

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sdkstep "github.com/raitonbl/sauron/plugin-sdk/step"
)

func foldOf(t *testing.T, events ...Event) *RunState {
	t.Helper()
	s := &RunState{}
	for _, e := range events {
		s.Apply(e)
	}
	return s
}

func roundTrip(t *testing.T, s *RunState) *RunState {
	t.Helper()
	content, err := json.Marshal(s)
	require.NoError(t, err)
	var got RunState
	require.NoError(t, json.Unmarshal(content, &got))
	return &got
}

func TestRunStateJSON(t *testing.T) {
	mismatch := &sdkstep.MismatchError{Expected: "green", Actual: "red"}
	// A scenario whose feature the plan does not list: it is in no feature, only in the run's scenarios.
	orphan := plannedScenario("01JD000000000000000000000D", "01JD00000000000000000000F9", "/c/f9.feature", 2, "d one")
	withOrphan := runStarted()
	withOrphan.Scenarios = append(withOrphan.Scenarios, orphan)
	tests := []struct {
		name   string
		events []Event
		assert func(t *testing.T, want, got *RunState)
	}{
		{
			name: "a run that never started stays unstarted",
			assert: func(t *testing.T, _, got *RunState) {
				assert.Empty(t, got.State)
				assert.Nil(t, got.Err)
				assert.Empty(t, got.Features)
				assert.Nil(t, got.Scenario(aULID))
			},
		},
		{
			name: "errors keep their text only",
			events: []Event{
				runStarted(),
				started(planA, 1),
				stepStarted(planA, 0, 1),
				stepFinished(planA, 0, StepStatus(StateFailed), mismatch, 2),
				finished(planA, Outcome(StateFailed), mismatch, 3),
				started(planB, 4),
				finished(planB, Outcome(StateErrored), errors.New("setup: engine down"), 5),
				RunFinishedEvent{Err: errors.New("plugin crashed"), At: at(6)},
			},
			assert: func(t *testing.T, want, got *RunState) {
				assert.Equal(t, "plugin crashed", errorText(got.Err))
				a, b := got.Scenario(aULID), got.Scenario(bULID)
				require.NotNil(t, a)
				require.NotNil(t, b)
				assert.Equal(t, mismatch.Error(), errorText(a.Steps[0].Err))
				assert.Equal(t, "green", a.Steps[0].Expected)
				assert.Equal(t, "red", a.Steps[0].Actual)
				assert.Nil(t, a.Err, "the scenario's error repeats its step's")
				assert.Equal(t, "setup: engine down", errorText(b.Err))
				assert.Nil(t, a.Steps[1].Err)
				assert.Equal(t, want.Count, got.Count)
				assert.Equal(t, want.State, got.State)
			},
		},
		{
			name:   "the private indexes are rebuilt, so the fold applies further events",
			events: []Event{runStarted(), started(planA, 1)},
			assert: func(t *testing.T, _, got *RunState) {
				require.Len(t, got.Features, 2)
				assert.Same(t, got.Scenario(aULID), got.Features[0].Scenarios[0])
				assert.Same(t, got.Feature(f2ULID), got.Features[1])
				assert.Equal(t, []string{aULID, bULID, cULID}, scenarioIDs(got))

				change := got.Apply(finished(planA, Outcome(StatePassed), nil, 2))

				assert.True(t, change.ScenarioStatesChanged)
				assert.Equal(t, StatePassed, got.Scenario(aULID).State)
				assert.Equal(t, 1, got.Features[0].Count.Passed)
				got.Apply(GroupStartedEvent{Group: "", At: at(3)})
				assert.Equal(t, at(3), got.Groups[0].StartDate)
			},
		},
		{
			name:   "a scenario in no listed feature keeps its place",
			events: []Event{withOrphan},
			assert: func(t *testing.T, _, got *RunState) {
				assert.Equal(t, []string{aULID, bULID, cULID, orphan.Pickle.Id}, scenarioIDs(got))
				assert.Len(t, got.Features[0].Scenarios, 2)
				assert.Len(t, got.Features[1].Scenarios, 1)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			want := foldOf(t, tt.events...)

			// Act
			got := roundTrip(t, want)

			// Assert
			again, err := json.Marshal(got)
			require.NoError(t, err)
			first, err := json.Marshal(want)
			require.NoError(t, err)
			assert.JSONEq(t, string(first), string(again))
			tt.assert(t, want, got)
		})
	}
}

func TestRunStateJSONDropsTheRoot(t *testing.T) {
	// Arrange
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	event := runStarted()
	event.Features[0].Source.Root = root
	event.Scenarios[0].Pickle.Source.Root = root
	want := foldOf(t, event)

	// Act
	got := roundTrip(t, want)

	// Assert
	assert.Nil(t, got.Features[0].Source.Root)
	assert.Nil(t, got.Scenario(aULID).Pickle.Source.Root)
	assert.Equal(t, "/c/f1.feature", got.Scenario(aULID).Pickle.Source.Path)
	assert.Same(t, got.Scenario(aULID), got.scenariosByLocation[planA.Pickle.Location()])
	assert.Same(t, root, want.Features[0].Source.Root, "marshalling leaves the fold as it was")
}

func scenarioIDs(s *RunState) []string {
	var ids []string
	for sc := range s.Scenarios() {
		ids = append(ids, sc.Pickle.Id)
	}
	return ids
}
