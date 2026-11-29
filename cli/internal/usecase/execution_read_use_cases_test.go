package usecase

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

const idleName = "Idle"

// refusal requires err to be an *Error of kind and returns its code, reason and detail.
func refusal(t *testing.T, err error, kind ErrorKind) (code, reason string, detail []FieldError) {
	t.Helper()
	var refused *Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, kind, refused.Kind)
	return refused.Code, refused.Reason, refused.Detail
}

const (
	testListEventID  = "01JDZ8LLLLLLLLLLLLLLLLLLLL"
	unknownID        = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	testScenarioADir = "gitlab/merge_request/" + testScenarioA
)

func TestListExecutionsUseCase(t *testing.T) {
	snapshot := func(id, name string, state service.State) service.ExecutionSnapshot {
		s := viewedSnapshot("/home/dev/reports/" + name)
		s.ID, s.Name, s.State, s.EventID = id, name, state, testListEventID
		return s
	}
	three := []service.ExecutionSnapshot{
		snapshot("01JDZ8AAAAAAAAAAAAAAAAAAAA", "First", service.StateRunning),
		snapshot("01JDZ8BBBBBBBBBBBBBBBBBBBB", "Second", service.StateRunning),
		snapshot("01JDZ8CCCCCCCCCCCCCCCCCCCC", idleName, service.StateStarting),
	}
	lists := func(all []service.ExecutionSnapshot) func(*servicemock.MockBasedExecutionService) {
		return func(executions *servicemock.MockBasedExecutionService) {
			executions.On("List").Return(all, testListEventID).Once()
		}
	}
	tests := []struct {
		name      string
		setup     func(executions *servicemock.MockBasedExecutionService)
		req       ListExecutionsRequest
		wantNames []string
		wantTotal int
		wantKind  ErrorKind
	}{
		{name: "no filter", setup: lists(three), wantNames: []string{"First", "Second", idleName}, wantTotal: 3},
		{name: "running", setup: lists(three), req: ListExecutionsRequest{State: service.StateRunning}, wantNames: []string{"First", "Second"}, wantTotal: 2},
		{name: "offset and limit", setup: lists(three), req: ListExecutionsRequest{PageRequest: PageRequest{Offset: 1, Limit: 1}}, wantNames: []string{"Second"}, wantTotal: 3},
		{name: "not a state", setup: func(*servicemock.MockBasedExecutionService) {}, req: ListExecutionsRequest{State: "NOPE"}, wantKind: ErrorKindInvalid},
		{name: "empty", setup: lists(nil), wantNames: []string{}, wantTotal: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.setup(executions)
			uc := newListExecutionsUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			executions.AssertExpectations(t)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				_, _, detail := refusal(t, err, tt.wantKind)
				assert.Equal(t, []FieldError{{Field: "state", Code: CodeInvalidRequest, Reason: "not a state"}}, detail)
				executions.AssertNotCalled(t, "List")
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			names, ids := []string{}, []string{}
			for _, e := range got.Items {
				names, ids = append(names, e.Name), append(ids, e.ID)
			}
			assert.Equal(t, tt.wantNames, names)
			assert.IsIncreasing(t, ids)
			assert.Equal(t, tt.wantTotal, got.Total)
			assert.Equal(t, testListEventID, got.EventID)
		})
	}
}

func TestGetExecutionUseCase(t *testing.T) {
	found := viewedSnapshot("/home/dev/reports/release-check")
	found.Count = service.ScenarioCount{Waiting: 2}
	tests := []struct {
		name     string
		setup    func(executions *servicemock.MockBasedExecutionService)
		wantKind ErrorKind
	}{
		{name: "found", setup: func(executions *servicemock.MockBasedExecutionService) {
			executions.On("Get", testExecutionID).Return(found, nil).Once()
		}},
		{name: "unknown", wantKind: ErrorKindNotFound, setup: func(executions *servicemock.MockBasedExecutionService) {
			executions.On("Get", testExecutionID).Return(service.ExecutionSnapshot{}, service.ErrNotFound).Once()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.setup(executions)
			uc := newGetExecutionUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), GetExecutionRequest{ID: testExecutionID})

			// Assert
			executions.AssertExpectations(t)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				_, reason, _ := refusal(t, err, tt.wantKind)
				assert.Equal(t, "no such execution", reason)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testExecutionID, got.ID)
			assert.Equal(t, service.StateRunning, got.State)
			assert.Equal(t, testViewEventID, got.EventID)
			counts := jsonObject(t, got)["scenarioCount"].(map[string]any)
			assert.Len(t, counts, 7)
			assert.Equal(t, 2.0, counts["WAITING"])
		})
	}
}

// viewArrangement is expectView or expectNoExecution.
type viewArrangement func(executions *servicemock.MockBasedExecutionService, id string, snapshot service.ExecutionSnapshot, events ...service.Event)

// assertOnlyViewed requires the use case to have read through View alone, views times.
func assertOnlyViewed(t *testing.T, executions *servicemock.MockBasedExecutionService, views int) {
	t.Helper()
	executions.AssertExpectations(t)
	executions.AssertNumberOfCalls(t, "View", views)
	executions.AssertNotCalled(t, "List")
	executions.AssertNotCalled(t, "Get", testExecutionID)
}

func TestListFeaturesUseCase(t *testing.T) {
	started, sc := runEvents(t)
	running := []service.Event{started, service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)}}
	tests := []struct {
		name     string
		view     viewArrangement
		events   []service.Event
		wantLen  int
		wantKind ErrorKind
	}{
		{name: "one feature", view: expectView, events: running, wantLen: 1},
		{name: "unknown execution", view: expectNoExecution, wantKind: ErrorKindNotFound},
		{name: "before RunStartedEvent", view: expectView, wantLen: 0},
		{name: "the event id is the snapshot's", view: expectView, events: running, wantLen: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot("/home/dev/reports/release-check"), tt.events...)
			uc := newListFeaturesUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), ListFeaturesRequest{ExecutionID: testExecutionID})

			// Assert
			assertOnlyViewed(t, executions, 1)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			require.Len(t, got.Items, tt.wantLen)
			assert.Equal(t, tt.wantLen, got.Total)
			assert.Equal(t, testViewEventID, got.EventID)
			for _, f := range got.Items {
				assert.Equal(t, testFeatureID, f.ID)
				assert.Equal(t, "Merge request pipelines", f.Name)
				assert.Equal(t, "gitlab/merge_request.feature", f.Path)
				assert.Equal(t, service.StateRunning, f.State)
				assert.Equal(t, 1, f.ScenarioCount.Running)
				assert.Equal(t, 1, f.ScenarioCount.Waiting)
			}
		})
	}
}

func TestListScenariosUseCase(t *testing.T) {
	started, sc := runEvents(t)
	events := []service.Event{
		started,
		service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
		service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
		service.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)},
	}
	notViewed := func(*servicemock.MockBasedExecutionService, string, service.ExecutionSnapshot, ...service.Event) {}
	tests := []struct {
		name      string
		view      viewArrangement
		req       ListScenariosRequest
		wantViews int
		wantIDs   []string
		wantTotal int
		wantKind  ErrorKind
	}{
		{name: "all", view: expectView, wantViews: 1, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
		{name: "feature", view: expectView, req: ListScenariosRequest{FeatureID: testFeatureID}, wantViews: 1, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
		{name: "unknown feature", view: expectView, req: ListScenariosRequest{FeatureID: unknownID}, wantViews: 1, wantIDs: []string{}, wantTotal: 0},
		{name: "waiting", view: expectView, req: ListScenariosRequest{State: "WAITING"}, wantViews: 1, wantIDs: []string{testScenarioB}, wantTotal: 1},
		{name: "not a state", view: notViewed, req: ListScenariosRequest{State: "nope"}, wantKind: ErrorKindInvalid},
		{name: "offset and limit", view: expectView, req: ListScenariosRequest{PageRequest: PageRequest{Offset: 1, Limit: 1}}, wantViews: 1, wantIDs: []string{testScenarioB}, wantTotal: 2},
		{name: "unknown execution", view: expectNoExecution, wantViews: 1, wantKind: ErrorKindNotFound},
		{name: "the event id is the snapshot's", view: expectView, wantViews: 1, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot("/home/dev/reports/release-check"), events...)
			req := tt.req
			req.ExecutionID = testExecutionID
			uc := newListScenariosUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			assertOnlyViewed(t, executions, tt.wantViews)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			ids := []string{}
			for _, s := range got.Items {
				ids = append(ids, s.ID)
				p := jsonObject(t, s)
				assert.NotContains(t, p, "step")
				assert.NotContains(t, p, "engine")
			}
			assert.Equal(t, tt.wantIDs, ids)
			assert.Equal(t, tt.wantTotal, got.Total)
			assert.Equal(t, testViewEventID, got.EventID)
		})
	}
}

func TestGetScenarioUseCase(t *testing.T) {
	started, sc := runEvents(t)
	events := []service.Event{
		started,
		service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
		service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
		service.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)},
		service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusPassed, At: atSecond(3)},
	}
	tests := []struct {
		name       string
		view       viewArrangement
		scenarioID string
		wantKind   ErrorKind
		wantReason string
	}{
		{name: "found", view: expectView, scenarioID: testScenarioA},
		{name: "unknown scenario", view: expectView, scenarioID: unknownID, wantKind: ErrorKindNotFound, wantReason: "no such scenario"},
		{name: "unknown execution", view: expectNoExecution, scenarioID: testScenarioA, wantKind: ErrorKindNotFound, wantReason: "no such execution"},
		{name: "the event id is the snapshot's", view: expectView, scenarioID: testScenarioA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot("/home/dev/reports/release-check"), events...)
			req := GetScenarioRequest{ExecutionID: testExecutionID, ScenarioID: tt.scenarioID}
			uc := newGetScenarioUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			assertOnlyViewed(t, executions, 1)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				_, reason, _ := refusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantReason, reason)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testScenarioA, got.ID)
			assert.Equal(t, testViewEventID, got.EventID)
			require.Len(t, got.Step, 2)
			assert.Equal(t, service.StatePassed, got.Step[0].State)
			require.NotNil(t, got.Step[0].Duration)
			assert.Equal(t, int64(1000), *got.Step[0].Duration)
			require.NotNil(t, got.Engine)
			assert.Equal(t, "a17c3e9", got.Engine.Commit)
			got.Step[0].State = service.StateFailed
			again, err := uc.Execute(t.Context(), req)
			require.NoError(t, err)
			assert.Equal(t, service.StatePassed, again.Step[0].State)
		})
	}
}

func TestScenarioFile(t *testing.T) {
	started, _ := runEvents(t)
	tests := []struct {
		name       string
		view       viewArrangement
		scenarioID string
		write      *string
		wantLines  []string
		wantKind   ErrorKind
		wantReason string
	}{
		{name: "the lines of the file", view: expectView, scenarioID: testScenarioA, write: new("one\ntwo\n{\"half"), wantLines: []string{"one", "two"}},
		{name: "a missing file has no lines", view: expectView, scenarioID: testScenarioA, wantLines: []string{}},
		{name: "unknown execution", view: expectNoExecution, scenarioID: testScenarioA, wantKind: ErrorKindNotFound, wantReason: "no such execution"},
		{name: "unknown scenario", view: expectView, scenarioID: unknownID, wantKind: ErrorKindNotFound, wantReason: "no such scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reportDirectory := t.TempDir()
			writeScenarioFile(t, reportDirectory, testScenarioADir, "logs.jsonl", tt.write)
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot(reportDirectory), started)

			// Act
			lines, state, err := scenarioFile(executions, testExecutionID, tt.scenarioID, "logs.jsonl")

			// Assert
			assertOnlyViewed(t, executions, 1)
			if tt.wantKind != 0 {
				_, reason, _ := refusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantReason, reason)
				return
			}
			require.NoError(t, err)
			got := make([]string, 0, len(lines))
			for _, line := range lines {
				got = append(got, string(line))
			}
			assert.Equal(t, tt.wantLines, got)
			assert.Equal(t, testScenarioA, state.Scenario.Id)
		})
	}
	t.Run("the state is a copy", func(t *testing.T) {
		// Arrange
		executions := &servicemock.MockBasedExecutionService{}
		expectView(executions, testExecutionID, viewedSnapshot(t.TempDir()), append([]service.Event{started}, scenarioWithTwoSteps(t)...)...)
		_, s, err := scenarioFile(executions, testExecutionID, testScenarioA, "logs.jsonl")
		require.NoError(t, err)
		require.NotEmpty(t, s.Steps)
		want := s.Steps[0].Text

		// Act
		s.Steps[0].Text = "changed"
		_, again, err := scenarioFile(executions, testExecutionID, testScenarioA, "logs.jsonl")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, want, again.Steps[0].Text)
	})
}

// nextEvent waits for one event or fails.
func nextEvent(t *testing.T, ch <-chan StreamEvent) StreamEvent {
	t.Helper()
	select {
	case ev, ok := <-ch:
		require.True(t, ok, "the subscription was closed")
		return ev
	case <-time.After(time.Second):
		require.FailNow(t, "no event")
		return StreamEvent{}
	}
}
