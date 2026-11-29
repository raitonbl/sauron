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

	"github.com/raitonbl/sauron/cli/internal/service"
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

func testPlannedScenario(id string, line int64) service.PlannedScenario {
	src := service.Source{Path: "/home/dev/features/gitlab/merge_request.feature", Collection: "gitlab"}
	pickle := &messages.Pickle{
		Id:       id,
		Name:     "scenario " + id,
		Location: &messages.Location{Line: line},
		Tags:     []*messages.PickleTag{{Name: "@gitlab"}, {Name: "@slow"}},
		Steps:    []*messages.PickleStep{{Text: "a commit is pushed"}, {Text: "the pipeline passes"}},
	}
	return service.PlannedScenario{
		Scenario:  service.Scenario{Source: src, Pickle: pickle},
		FeatureID: testFeatureID,
		Group:     "gitlab",
		Keywords:  []string{"When", "Then"},
		Lines:     []int64{line + 1, line + 2},
		Directory: "gitlab/merge_request/" + id,
	}
}

// runEvents is one feature of two scenarios of two steps each.
func runEvents(t *testing.T) (service.RunStartedEvent, []service.Scenario) {
	t.Helper()
	a, b := testPlannedScenario(testScenarioA, 3), testPlannedScenario(testScenarioB, 9)
	started := service.RunStartedEvent{
		RunID: testExecutionID,
		Name:  "Release check",
		Path:  "/home/dev/features",
		At:    testNow,
		Features: []service.PlannedFeature{{
			ID:          testFeatureID,
			Name:        "Merge request pipelines",
			Description: "Pipelines for merge requests",
			Source:      a.Scenario.Source,
		}},
		Scenarios: []service.PlannedScenario{a, b},
	}
	return started, []service.Scenario{a.Scenario, b.Scenario}
}

func testActivity() service.EngineActivity {
	return service.EngineActivity{
		Branch:          "sauron/cancel-old-91c2d0",
		Commit:          "a17c3e9",
		MergeRequestID:  483,
		MergeRequestURL: "https://gitlab.example/acme/app/-/merge_requests/483",
		GitEvent:        "push",
		GitEventAt:      atSecond(1),
		Workflows:       []service.WorkflowRun{{ID: "91851", URL: "https://gitlab.example/acme/app/-/pipelines/91851"}},
	}
}

// jsonObject marshals v and decodes it back as a generic object.
func jsonObject(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

// at is the value at a dot-separated path, nil when absent.
func at(m map[string]any, path string) any {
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
		MaximumConcurrency: 2, ReportDirectory: "/r", State: service.StateFailed, Error: "boom",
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
			given:   Execution{ID: testExecutionID, Name: "Release check", State: service.StateStarting, CreationDate: testNow},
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
	planned := testPlannedScenario(testScenarioA, 3)
	failed := &service.ScenarioState{
		PlannedScenario: planned,
		State:           service.StateFailed,
		FailedStep:      0,
		WaitingDate:     testNow, StartDate: atSecond(1), CompletionDate: atSecond(3),
		Activity: testActivity(),
		Steps: []service.StepState{
			{Index: 0, Keyword: "When", Text: "a commit is pushed", State: service.StateFailed, StartDate: atSecond(1), Duration: 1500 * time.Millisecond, Err: errors.New("rejected")},
			{Index: 1, Keyword: "Then", Text: "the pipeline passes", State: service.StateSkipped},
		},
	}
	setup := &service.ScenarioState{PlannedScenario: planned, State: service.StateErrored, FailedStep: -1, Err: errors.New("setup failed"),
		Steps: []service.StepState{{Index: 0}, {Index: 1}}}
	waiting := &service.ScenarioState{PlannedScenario: planned, State: service.StateWaiting, FailedStep: -1, WaitingDate: testNow,
		Steps: []service.StepState{{Index: 0}, {Index: 1}}}
	noMergeRequest := &service.ScenarioState{PlannedScenario: planned, State: service.StateRunning, FailedStep: -1,
		Activity: service.EngineActivity{Branch: "b", MergeRequestURL: "u"}}

	tests := []struct {
		name   string
		given  *service.ScenarioState
		full   bool
		assert func(t *testing.T, got map[string]any)
	}{
		{
			name: "list form has no step and no engine", given: failed,
			assert: func(t *testing.T, got map[string]any) {
				assert.NotContains(t, got, "step")
				assert.NotContains(t, got, "engine")
				assert.Equal(t, []any{"@gitlab", "@slow"}, got["tag"])
				assert.Equal(t, "gitlab", got["executionGroup"])
				assert.EqualValues(t, 3, got["line"])
				assert.EqualValues(t, 2, got["stepCount"])
				assert.EqualValues(t, 2, got["finishedStepCount"])
			},
		},
		{
			name: "full form of a failed scenario", given: failed, full: true,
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
				assert.EqualValues(t, 483, at(got, "engine.mergeRequest.id"))
				assert.Equal(t, "push", at(got, "engine.gitEvent"))
			},
		},
		{
			name: "a setup error is the scenario's", given: setup, full: true,
			assert: func(t *testing.T, got map[string]any) {
				assert.Equal(t, "setup failed", got["error"])
				assert.NotContains(t, got, "engine")
			},
		},
		{
			name: "waiting", given: waiting, full: true,
			assert: func(t *testing.T, got map[string]any) {
				for _, key := range []string{"startDate", "completionDate", "reason", "error", "currentStep", "engine"} {
					assert.NotContains(t, got, key)
				}
				assert.Equal(t, "2026-11-28T10:00:00Z", got["waitingDate"])
				for _, s := range got["step"].([]any) {
					assert.NotContains(t, s, "state")
				}
			},
		},
		{
			name: "merge request id 0 gives no mergeRequest", given: noMergeRequest, full: true,
			assert: func(t *testing.T, got map[string]any) {
				assert.Equal(t, "b", at(got, "engine.branch"))
				assert.Nil(t, at(got, "engine.mergeRequest"))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := jsonObject(t, scenarioOf(tt.given, tt.full))

			// Assert
			assert.Equal(t, testScenarioA, got["id"])
			assert.Equal(t, testFeatureID, got["featureId"])
			tt.assert(t, got)
		})
	}
}

func TestScenarioOfCopiesItsSlices(t *testing.T) {
	// Arrange
	sc := &service.ScenarioState{PlannedScenario: testPlannedScenario(testScenarioA, 3), FailedStep: -1,
		Steps: []service.StepState{{Index: 0, Text: "x"}}}
	got := scenarioOf(sc, true)

	// Act
	sc.Steps[0].Text = "changed"

	// Assert
	assert.Equal(t, "x", got.Step[0].Text)
}

func TestFeatureOf(t *testing.T) {
	// Arrange
	f := &service.FeatureState{
		ID: testFeatureID, Name: "F", Source: service.Source{Path: "/c/gitlab/a.feature", Collection: "gitlab"},
		State:     service.StateRunning,
		StartDate: atSecond(1).In(time.FixedZone("x", 3600)),
	}

	// Act
	got := featureOf(f)

	// Assert
	assert.Equal(t, "gitlab/a.feature", got.Path)
	assert.Equal(t, time.UTC, got.StartDate.Location())
	assert.True(t, got.CompletionDate.IsZero())
}

func TestPaginate(t *testing.T) {
	items := []int{0, 1, 2, 3, 4}
	tests := []struct {
		name          string
		offset, limit int
		want          []int
	}{
		{name: "all", want: []int{0, 1, 2, 3, 4}},
		{name: "a middle page", offset: 2, limit: 2, want: []int{2, 3}},
		{name: "a short last page", offset: 4, limit: 10, want: []int{4}},
		{name: "past the end", offset: 9, want: []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := paginate(items, tt.offset, tt.limit)

			// Assert
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewPage(t *testing.T) {
	tests := []struct {
		name      string
		req       PageRequest
		eventID   string
		wantItems []string
	}{
		{name: "no bounds is all", wantItems: []string{"a", "b", "c"}},
		{name: "offset and limit", req: PageRequest{Offset: 1, Limit: 1}, wantItems: []string{"b"}},
		{name: "offset past the end is empty, not nil", req: PageRequest{Offset: 9}, wantItems: []string{}},
		{name: "a negative offset starts at 0", req: PageRequest{Offset: -1, Limit: 2}, wantItems: []string{"a", "b"}},
		{name: "the event id is kept", eventID: "01J", wantItems: []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			all := []string{"a", "b", "c"}

			// Act
			page := newPage(all, tt.req, tt.eventID)

			// Assert
			require.NotNil(t, page.Items)
			assert.Equal(t, tt.wantItems, page.Items)
			assert.Equal(t, 3, page.Total, "total counts before the page")
			assert.Equal(t, tt.eventID, page.EventID)
		})
	}
}

func TestNewPageCopiesItsItems(t *testing.T) {
	// Arrange
	all := []string{"a", "b", "c"}

	// Act
	page := newPage(all, PageRequest{}, "")
	page.Items[0] = "changed"

	// Assert
	assert.Equal(t, "a", all[0])
}

func TestExecutionOf(t *testing.T) {
	tests := []struct {
		name string
		in   service.ExecutionSnapshot
		want Execution
	}{
		{
			name: "every field is copied",
			in: service.ExecutionSnapshot{
				ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
				Parameters: map[string]string{"version": "1"}, MaximumConcurrency: 2,
				State: service.StateFailed, Error: "run: boom",
				CreationDate: testNow, StartDate: testNow.Add(time.Second), CompletionDate: testNow.Add(time.Minute),
				Count: service.ScenarioCount{Passed: 1, Failed: 1}, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
			},
			want: Execution{
				ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
				Parameters: map[string]string{"version": "1"}, MaximumConcurrency: 2,
				State: service.StateFailed, Error: "run: boom",
				CreationDate: testNow, StartDate: testNow.Add(time.Second), CompletionDate: testNow.Add(time.Minute),
				ScenarioCount: service.ScenarioCount{Passed: 1, Failed: 1}, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
			},
		},
		{name: "the zero snapshot is the zero execution"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got := executionOf(in)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
