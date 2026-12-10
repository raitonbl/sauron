package usecase

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

const (
	testExecutionID = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
	testFeatureID   = "01JDZ8FFFFFFFFFFFFFFFFFFFF"
	testScenarioA   = "01JDZ8SAAAAAAAAAAAAAAAAAAA"
	testScenarioB   = "01JDZ8SBBBBBBBBBBBBBBBBBBB"
)

var testNow = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

func atSecond(s int) time.Time {
	return testNow.Add(time.Duration(s) * time.Second)
}

func newTestScenario(id string, line int64) model.Scenario {
	src := model.FeatureSource{Path: "/home/dev/features/gitlab/merge_request.feature", Project: "gitlab"}
	pickle := &messages.Pickle{
		Id:       id,
		Name:     "scenario " + id,
		Location: &messages.Location{Line: line},
		Tags:     []*messages.PickleTag{{Name: "@gitlab"}, {Name: "@slow"}},
		Steps:    []*messages.PickleStep{{Text: "a commit is pushed"}, {Text: "the pipeline passes"}},
	}
	return model.Scenario{
		Pickle:       model.SourcedPickle{Source: src, Pickle: pickle},
		FeatureID:    testFeatureID,
		Group:        "gitlab",
		StepKeywords: []string{"When", "Then"},
		StepLines:    []int64{line + 1, line + 2},
		Directory:    "gitlab/merge_request/" + id,
	}
}

// One feature of two scenarios of two steps each.
func startedRunOfTwoScenarios(t *testing.T) (model.RunStartedEvent, []model.SourcedPickle) {
	t.Helper()
	a, b := newTestScenario(testScenarioA, 3), newTestScenario(testScenarioB, 9)
	started := model.RunStartedEvent{
		RunID: testExecutionID,
		Name:  "Release check",
		Path:  "/home/dev/features",
		At:    testNow,
		Features: []model.Feature{{
			ID:          testFeatureID,
			Name:        "Merge request pipelines",
			Description: "Pipelines for merge requests",
			Source:      a.Pickle.Source,
		}},
		Scenarios: []model.Scenario{a, b},
	}
	return started, []model.SourcedPickle{a.Pickle, b.Pickle}
}

func testActivity() model.EngineActivity {
	return model.EngineActivity{
		Branch:          "sauron/cancel-old-91c2d0",
		Commit:          "a17c3e9",
		CommitMessage:   "test(sauron): change made by sauron-cli execution nightly (01JDZ8AAAAAAAAAAAAAAAAAAAA)",
		CommitURL:       "https://gitlab.example/acme/app/-/commit/a17c3e9",
		MergeRequestID:  483,
		MergeRequestURL: "https://gitlab.example/acme/app/-/merge_requests/483",
		GitEvent:        "push",
		GitEventAt:      atSecond(1),
		Workflows:       []model.WorkflowRun{{ID: "91851", URL: "https://gitlab.example/acme/app/-/pipelines/91851"}},
	}
}

func jsonObject(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func valueAtPath(m map[string]any, path string) any {
	var cur any = m
	for key := range strings.SplitSeq(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		if cur, ok = obj[key]; !ok {
			return nil
		}
	}
	return cur
}

func TestExecutionJSON(t *testing.T) {
	failed := Execution{
		ID: testExecutionID, Name: "Release check", Path: "/p", Parameters: map[string]string{"version": "1"},
		MaximumConcurrency: 2, ReportDirectory: "/r", State: model.ExecutionStateFailed, Error: "boom",
		CreationDate: testNow, StartDate: atSecond(1), CompletionDate: atSecond(2),
	}
	tests := []struct {
		name    string
		given   Execution
		present []string
		absent  []string
	}{
		{
			name:    "starting",
			given:   Execution{ID: testExecutionID, Name: "Release check", State: model.ExecutionStateStarting, CreationDate: testNow},
			present: []string{"id", "name", "path", "maximumConcurrency", "reportDirectory", "state", "creationDate", "scenarioCount"},
			absent:  []string{"startDate", "completionDate", "error", "parameters"},
		},
		{
			name:    "failed",
			given:   failed,
			present: []string{"startDate", "completionDate", "error", "parameters", "scenarioCount"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := jsonObject(t, tt.given)

			// Assert
			for _, key := range tt.present {
				assert.Contains(t, got, key)
			}
			for _, key := range tt.absent {
				assert.NotContains(t, got, key)
			}
			assert.Len(t, got["scenarioCount"], 7)
			assert.NotContains(t, got, "EventID")
		})
	}
}

func TestScenarioOf(t *testing.T) {
	planned := newTestScenario(testScenarioA, 3)
	failed := &model.ScenarioState{
		Scenario:        planned,
		State:           model.StateFailed,
		FailedStepIndex: 0,
		PendingDate:     testNow, StartDate: atSecond(1), CompletionDate: atSecond(3),
		Activity: testActivity(),
		Steps: []model.StepState{
			{Index: 0, Keyword: "When", Text: "a commit is pushed", State: model.StateFailed, StartDate: atSecond(1), Duration: 1500 * time.Millisecond, Err: errors.New("rejected")},
			{Index: 1, Keyword: "Then", Text: "the pipeline passes", State: model.StateSkipped},
		},
	}
	setup := &model.ScenarioState{Scenario: planned, State: model.StateErrored, FailedStepIndex: -1, Err: errors.New("setup failed"),
		Steps: []model.StepState{{Index: 0}, {Index: 1}}}
	pending := &model.ScenarioState{Scenario: planned, State: model.StatePending, FailedStepIndex: -1, PendingDate: testNow,
		Steps: []model.StepState{{Index: 0}, {Index: 1}}}
	noMergeRequest := &model.ScenarioState{Scenario: planned, State: model.StateRunning, FailedStepIndex: -1,
		Activity: model.EngineActivity{Branch: "b", MergeRequestURL: "u"}}
	tagged := newTestScenario(testScenarioA, 3)
	tagged.Pickle.Tags = append(tagged.Pickle.Tags, &messages.PickleTag{Name: "@sauron_preset_prod"}, &messages.PickleTag{Name: "@sauron_preset_staging"})
	withPreset := &model.ScenarioState{Scenario: tagged, State: model.StatePending, FailedStepIndex: -1}

	tests := []struct {
		name       string
		given      *model.ScenarioState
		scenarioOf func(*model.ScenarioState) Scenario
		assert     func(t *testing.T, got map[string]any)
	}{
		{
			name: "list form has no step and no engine", given: failed, scenarioOf: listedScenarioOf,
			assert: func(t *testing.T, got map[string]any) {
				assert.NotContains(t, got, "step")
				assert.NotContains(t, got, "engine")
				assert.Equal(t, []any{"@gitlab", "@slow"}, got["tag"])
				assert.Equal(t, "gitlab", got["executionGroup"])
				assert.NotContains(t, got, "preset")
				assert.EqualValues(t, 3, got["line"])
				assert.EqualValues(t, 2, got["stepCount"])
				assert.EqualValues(t, 2, got["finishedStepCount"])
			},
		},
		{
			name: "the preset its nearest preset tag names", given: withPreset, scenarioOf: listedScenarioOf,
			assert: func(t *testing.T, got map[string]any) {
				assert.Equal(t, "staging", got["preset"])
			},
		},
		{
			name: "full form of a failed scenario", given: failed, scenarioOf: fullScenarioOf,
			assert: func(t *testing.T, got map[string]any) {
				steps := got["step"].([]any)
				require.Len(t, steps, 2)
				first, skipped := steps[0].(map[string]any), steps[1].(map[string]any)
				assert.Equal(t, "rejected", first["error"])
				assert.EqualValues(t, 1500, first["duration"])
				assert.Equal(t, "SKIPPED", skipped["state"])
				assert.NotContains(t, skipped, "duration")
				assert.NotContains(t, skipped, "startDate")
				assert.NotContains(t, got, "error")
				assert.EqualValues(t, 483, valueAtPath(got, "engine.mergeRequest.id"))
				assert.Equal(t, "push", valueAtPath(got, "engine.gitEvent"))
				assert.Equal(t, testActivity().CommitMessage, valueAtPath(got, "engine.commitMessage"))
				assert.Equal(t, testActivity().CommitURL, valueAtPath(got, "engine.commitUrl"))
			},
		},
		{
			name: "a setup error is the scenario's", given: setup, scenarioOf: fullScenarioOf,
			assert: func(t *testing.T, got map[string]any) {
				assert.Equal(t, "setup failed", got["error"])
				assert.NotContains(t, got, "engine")
			},
		},
		{
			name: "pending", given: pending, scenarioOf: fullScenarioOf,
			assert: func(t *testing.T, got map[string]any) {
				for _, key := range []string{"startDate", "completionDate", "reason", "error", "currentStep", "engine"} {
					assert.NotContains(t, got, key)
				}
				assert.Equal(t, "2026-11-28T10:00:00Z", got["pendingDate"])
				for _, s := range got["step"].([]any) {
					assert.NotContains(t, s, "state")
				}
			},
		},
		{
			name: "merge request id 0 gives no mergeRequest", given: noMergeRequest, scenarioOf: fullScenarioOf,
			assert: func(t *testing.T, got map[string]any) {
				assert.Equal(t, "b", valueAtPath(got, "engine.branch"))
				assert.Nil(t, valueAtPath(got, "engine.mergeRequest"))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := jsonObject(t, tt.scenarioOf(tt.given))

			// Assert
			assert.Equal(t, testScenarioA, got["id"])
			assert.Equal(t, testFeatureID, got["featureId"])
			tt.assert(t, got)
		})
	}
}

func TestScenarioOfCopiesItsSlices(t *testing.T) {
	// Arrange
	sc := &model.ScenarioState{Scenario: newTestScenario(testScenarioA, 3), FailedStepIndex: -1,
		Steps: []model.StepState{{Index: 0, Text: "x"}}}
	got := fullScenarioOf(sc)

	// Act
	sc.Steps[0].Text = "changed"

	// Assert
	assert.Equal(t, "x", got.Step[0].Text)
}

func TestFeatureOf(t *testing.T) {
	// Arrange
	f := &model.FeatureState{
		ID: testFeatureID, Name: "F", Preset: "prod", Source: model.FeatureSource{Path: "/c/gitlab/a.feature", Project: "gitlab"},
		State:     model.StateRunning,
		StartDate: atSecond(1).In(time.FixedZone("x", 3600)),
	}

	// Act
	got := featureOf(f)

	// Assert
	assert.Equal(t, "a.feature", got.Path)
	assert.Equal(t, "prod", got.Preset)
	assert.Equal(t, time.UTC, got.StartDate.Location())
	assert.True(t, got.CompletionDate.IsZero())
}

// A record kept before features could sit in a sub-folder has no Dir: its features list as they did.
func TestFeatureOfARecordKeptBeforeSubFolders(t *testing.T) {
	// Arrange
	record := `{"ID":"` + testExecutionID + `","Name":"Release check","Path":"","State":"COMPLETE",` +
		`"Features":[{"ID":"` + testFeatureID + `","Name":"F","Description":"",` +
		`"Source":{"Path":"/c/gitlab/a.feature","Project":"gitlab","Root":null},"State":"PASSED"}],"Scenarios":[]}`
	var state model.RunState

	// Act
	err := json.Unmarshal([]byte(record), &state)

	// Assert
	require.NoError(t, err)
	require.Len(t, state.Features, 1)
	got := featureOf(state.Features[0])
	assert.Equal(t, testFeatureID, got.ID)
	assert.Equal(t, "a.feature", got.Path)
	again, err := json.Marshal(state)
	require.NoError(t, err)
	assert.NotContains(t, string(again), `"Dir"`, "a root-only record is written as it always was")
}

// A record kept before the ref, the counts and the error code were recorded still reads, and lists without them.
func TestNewExecutionOfARecordKeptBeforeItsNewFields(t *testing.T) {
	// Arrange
	record := `{"ID":"` + testExecutionID + `","Name":"Release check","Path":"/home/dev/features","ReportDirectory":"",` +
		`"Project":"features","Commit":"","Scenarios":null,"Parameters":null,"PresetParameters":null,"MaximumConcurrency":1,` +
		`"Tags":null,"Description":"","State":"ERRORED","Error":"interrupted: Sauron stopped"}`
	var snapshot model.ExecutionSnapshot

	// Act
	err := json.Unmarshal([]byte(record), &snapshot)

	// Assert
	require.NoError(t, err)
	got, err := json.Marshal(NewExecution(snapshot))
	require.NoError(t, err)
	assert.Contains(t, string(got), `"state":"ERRORED"`)
	for _, absent := range []string{`"ref"`, `"numberOfFeatures"`, `"numberOfSelectedScenarios"`, `"errorCode"`} {
		assert.NotContains(t, string(got), absent)
	}
}

func TestNewExecution(t *testing.T) {
	tests := []struct {
		name string
		in   model.ExecutionSnapshot
		want Execution
	}{
		{
			name: "every field is copied",
			in: model.ExecutionSnapshot{
				ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
				Project: "features", Commit: "0123abc", Ref: "main", Scenarios: []string{"deploy.feature"},
				NumberOfFeatures: 1, NumberOfSelectedScenarios: 4,
				Parameters: map[string]string{"version": "1"}, PresetParameters: map[string]map[string]string{"prod": {"version": "2"}},
				MaximumConcurrency: 2, Tags: []string{"release"}, Description: "Before the tag",
				State: model.ExecutionStateErrored, Error: "run: boom", ErrorCode: model.ExecutionErrorCodeInternal,
				CreationDate: testNow, StartDate: testNow.Add(time.Second), CompletionDate: testNow.Add(time.Minute),
				Count: model.ScenarioCount{Passed: 1, Failed: 1}, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
			},
			want: Execution{
				ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", Project: "features", ReportDirectory: "/home/dev/report",
				Commit: "0123abc", Ref: "main", Scenario: []string{"deploy.feature"}, NumberOfFeatures: 1, NumberOfSelectedScenarios: 4,
				Parameters: map[string]string{"version": "1"}, PresetParameters: map[string]map[string]string{"prod": {"version": "2"}},
				MaximumConcurrency: 2, Tags: []string{"release"}, Description: "Before the tag",
				State: model.ExecutionStateErrored, Error: "run: boom", ErrorCode: model.ExecutionErrorCodeInternal,
				CreationDate: testNow, StartDate: testNow.Add(time.Second), CompletionDate: testNow.Add(time.Minute),
				ScenarioCount: model.ScenarioCount{Passed: 1, Failed: 1}, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
			},
		},
		{name: "the zero snapshot is the zero execution but for its empty tags and scenarios", want: Execution{Tags: []string{}, Scenario: []string{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got := NewExecution(in)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
