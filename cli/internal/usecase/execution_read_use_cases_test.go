package usecase

import (
	"cmp"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// idleName is the execution replayingLauncher starts without replaying anything.
const idleName = "Idle"

// replayingLauncher publishes events and waits for them to be folded, as the runner does, then records the launch and runs until cancelled.
func replayingLauncher(l *launches, events ...service.Event) ExecutionLauncher {
	return func(ctx context.Context, cfg config.Configuration, req RunRequest) (*RunResult, error) {
		if req.Name != idleName {
			for _, ev := range events {
				req.Events.Publish(ev)
			}
		}
		req.Events.Close()
		req.Events.Wait()
		l.record(cfg, req)
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

// startedRegistry's executions have folded RunStartedEvent, except the one named idleName.
func startedRegistry(t *testing.T, more ...service.Event) (*executionRegistry, *launches) {
	t.Helper()
	started, _ := runEvents(t)
	l := &launches{}
	r, _ := newTestRegistry(t, replayingLauncher(l, append([]service.Event{started}, more...)...))
	return r, l
}

// refusal requires err to be an *Error of kind and returns its code, reason and detail.
func refusal(t *testing.T, err error, kind ErrorKind) (code, reason string, detail []FieldError) {
	t.Helper()
	var refused *Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, kind, refused.Kind)
	return refused.Code, refused.Reason, refused.Detail
}

func TestListExecutionsUseCase(t *testing.T) {
	tests := []struct {
		name      string
		empty     bool
		req       ListExecutionsRequest
		wantNames []string
		wantTotal int
		wantKind  ErrorKind
	}{
		{name: "no filter", wantNames: []string{"First", "Second", idleName}, wantTotal: 3},
		{name: "running", req: ListExecutionsRequest{State: service.StateRunning}, wantNames: []string{"First", "Second"}, wantTotal: 2},
		{name: "offset and limit", req: ListExecutionsRequest{PageRequest: PageRequest{Offset: 1, Limit: 1}}, wantNames: []string{"Second"}, wantTotal: 3},
		{name: "not a state", req: ListExecutionsRequest{State: "NOPE"}, wantKind: ErrorKindInvalid},
		{name: "empty registry", empty: true, wantNames: []string{}, wantTotal: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, l := startedRegistry(t)
			if !tt.empty {
				for _, name := range []string{"First", "Second", idleName} {
					createRunning(t, r, l, name)
				}
			}
			uc := NewListExecutionsUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				_, _, detail := refusal(t, err, tt.wantKind)
				assert.Equal(t, []FieldError{{Field: "state", Code: CodeInvalidRequest, Reason: "not a state"}}, detail)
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
			assert.Equal(t, r.events.LastID(), got.EventID)
		})
	}
}

func TestGetExecutionUseCase(t *testing.T) {
	tests := []struct {
		name     string
		unknown  bool
		wantKind ErrorKind
	}{
		{name: "found"},
		{name: "unknown", unknown: true, wantKind: ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, l := startedRegistry(t)
			id := createRunning(t, r, l, "Release check").view.ID
			if tt.unknown {
				id = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
			}
			uc := NewGetExecutionUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), GetExecutionRequest{ID: id})

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, id, got.ID)
			assert.Equal(t, service.StateRunning, got.State)
			counts := jsonObject(t, got)["scenarioCount"].(map[string]any)
			assert.Len(t, counts, 7)
			assert.Equal(t, 2.0, counts["WAITING"])
		})
	}
}

func TestListFeaturesUseCase(t *testing.T) {
	tests := []struct {
		name     string
		execName string
		unknown  bool
		wantLen  int
		wantKind ErrorKind
	}{
		{name: "one feature", execName: "Release check", wantLen: 1},
		{name: "unknown execution", execName: "Release check", unknown: true, wantKind: ErrorKindNotFound},
		{name: "before RunStartedEvent", execName: idleName, wantLen: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			_, sc := runEvents(t)
			r, l := startedRegistry(t, service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)})
			id := createRunning(t, r, l, tt.execName).view.ID
			if tt.unknown {
				id = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
			}
			uc := NewListFeaturesUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), ListFeaturesRequest{ExecutionID: id})

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			require.Len(t, got.Items, tt.wantLen)
			assert.Equal(t, tt.wantLen, got.Total)
			assert.Equal(t, r.events.LastID(), got.EventID)
			if tt.wantLen == 0 {
				return
			}
			f := got.Items[0]
			assert.Equal(t, testFeatureID, f.ID)
			assert.Equal(t, "Merge request pipelines", f.Name)
			assert.Equal(t, "gitlab/merge_request.feature", f.Path)
			assert.Equal(t, service.StateRunning, f.State)
			assert.Equal(t, 1, f.ScenarioCount.Running)
			assert.Equal(t, 1, f.ScenarioCount.Waiting)
		})
	}
}

func TestListScenariosUseCase(t *testing.T) {
	tests := []struct {
		name      string
		unknown   bool
		req       ListScenariosRequest
		wantIDs   []string
		wantTotal int
		wantKind  ErrorKind
	}{
		{name: "all", wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
		{name: "feature", req: ListScenariosRequest{FeatureID: testFeatureID}, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
		{name: "unknown feature", req: ListScenariosRequest{FeatureID: "01ARZ3NDEKTSV4RRFFQ69G5FAV"}, wantIDs: []string{}, wantTotal: 0},
		{name: "waiting", req: ListScenariosRequest{State: "WAITING"}, wantIDs: []string{testScenarioB}, wantTotal: 1},
		{name: "not a state", req: ListScenariosRequest{State: "nope"}, wantKind: ErrorKindInvalid},
		{name: "offset and limit", req: ListScenariosRequest{PageRequest: PageRequest{Offset: 1, Limit: 1}}, wantIDs: []string{testScenarioB}, wantTotal: 2},
		{name: "unknown execution", unknown: true, wantKind: ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			_, sc := runEvents(t)
			r, l := startedRegistry(t,
				service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
				service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
				service.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)})
			req := tt.req
			req.ExecutionID = createRunning(t, r, l, "Release check").view.ID
			if tt.unknown {
				req.ExecutionID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
			}
			uc := NewListScenariosUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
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
			assert.Equal(t, r.events.LastID(), got.EventID)
		})
	}
}

func TestGetScenarioUseCase(t *testing.T) {
	tests := []struct {
		name       string
		scenarioID string
		wantKind   ErrorKind
	}{
		{name: "found", scenarioID: testScenarioA},
		{name: "unknown scenario", scenarioID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", wantKind: ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			_, sc := runEvents(t)
			r, l := startedRegistry(t,
				service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
				service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
				service.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)},
				service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusPassed, At: atSecond(3)})
			req := GetScenarioRequest{ExecutionID: createRunning(t, r, l, "Release check").view.ID, ScenarioID: tt.scenarioID}
			uc := NewGetScenarioUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				_, reason, _ := refusal(t, err, tt.wantKind)
				assert.Equal(t, "no such scenario", reason)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testScenarioA, got.ID)
			assert.Equal(t, r.events.LastID(), got.EventID)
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

// scenarioDirOf is the scenario's report folder, which the test writes into.
func scenarioDirOf(t *testing.T, e *execution, id string) string {
	t.Helper()
	e.mu.RLock()
	defer e.mu.RUnlock()
	s := e.scenarioState(id)
	require.NotNil(t, s)
	return filepath.Join(e.view.ReportDirectory, filepath.FromSlash(s.Directory))
}

func TestScenarioFile(t *testing.T) {
	tests := []struct {
		name        string
		executionID string
		scenarioID  string
		write       *string
		wantLines   []string
		wantKind    ErrorKind
		wantReason  string
	}{
		{name: "the lines of the file", write: new("one\ntwo\n{\"half"), wantLines: []string{"one", "two"}},
		{name: "a missing file has no lines", wantLines: []string{}},
		{name: "unknown execution", executionID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", wantKind: ErrorKindNotFound, wantReason: "no such execution"},
		{name: "unknown scenario", scenarioID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", wantKind: ErrorKindNotFound, wantReason: "no such scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, executionID := registryWithScenarioLog(t, tt.write)

			// Act
			lines, state, err := r.scenarioFile(cmp.Or(tt.executionID, executionID), cmp.Or(tt.scenarioID, testScenarioA), "logs.jsonl")

			// Assert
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
		r, l := startedRegistry(t, scenarioWithTwoSteps(t)...)
		e := createRunning(t, r, l, "First")
		_, s, err := r.scenarioFile(e.view.ID, testScenarioA, "logs.jsonl")
		require.NoError(t, err)
		require.NotEmpty(t, s.Steps)
		want := s.Steps[0].Text

		// Act
		s.Steps[0].Text = "changed"
		_, again, err := r.scenarioFile(e.view.ID, testScenarioA, "logs.jsonl")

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
