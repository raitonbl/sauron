package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func scenarioRouteCases(t *testing.T) []routeCase {
	t.Helper()
	scenarios := sample[[]executionusecase.Scenario](t, "scenario-list.json")
	scenario := sample[executionusecase.Scenario](t, "scenario.json")
	scenario.EventID = eventID
	failed := sample[executionusecase.Scenario](t, "scenario-failed.json")
	failed.EventID = eventID
	logEntries := sample[[]executionusecase.LogEntry](t, "log.json")
	trace := sample[executionusecase.Trace](t, "trace.json")
	return []routeCase{
		{
			name: "scenario list", method: http.MethodGet, target: executionPath + "/scenario?featureId=" + featureID + "&state=FAILED&offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListScenarios.On("Execute", mock.Anything, executionusecase.ListScenariosRequest{ExecutionID: executionID, FeatureID: featureID, State: "FAILED", Offset: 1, Limit: 1}).
					Return(&appusecase.Page[executionusecase.Scenario]{Items: scenarios, Total: len(scenarios), EventID: eventID}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("scenario-list.json"),
		},
		{
			name: "scenario get, a running one", method: http.MethodGet, target: scenarioPath,
			arrange: func(m *fixtureMocks) {
				m.GetScenario.On("Execute", mock.Anything, executionusecase.GetScenarioRequest{ExecutionID: executionID, ScenarioID: scenarioID}).Return(&scenario, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("scenario.json"),
		},
		{
			name: "scenario get, a failed one", method: http.MethodGet, target: executionPath + "/scenario/" + failedScenarioID,
			arrange: func(m *fixtureMocks) {
				m.GetScenario.On("Execute", mock.Anything, executionusecase.GetScenarioRequest{ExecutionID: executionID, ScenarioID: failedScenarioID}).Return(&failed, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("scenario-failed.json"),
		},
		{
			name: "log", method: http.MethodGet, target: scenarioPath + "/log?offset=100&limit=50",
			arrange: func(m *fixtureMocks) {
				m.ReadScenarioLog.On("Execute", mock.Anything, executionusecase.ReadScenarioLogRequest{ExecutionID: executionID, ScenarioID: scenarioID, Offset: 100, Limit: 50}).
					Return(&appusecase.Page[executionusecase.LogEntry]{Items: logEntries, Total: 112}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": "", "X-Total-Count": "112"}, assertBody: goldenBody("log.json"),
		},
		{
			name: "log, a line that is not UTF-8", method: http.MethodGet, target: scenarioPath + "/log",
			arrange: func(m *fixtureMocks) {
				m.ReadScenarioLog.On("Execute", mock.Anything, executionusecase.ReadScenarioLogRequest{ExecutionID: executionID, ScenarioID: scenarioID}).
					Return(&appusecase.Page[executionusecase.LogEntry]{Items: []executionusecase.LogEntry{{Message: "caf\xe9"}}, Total: 1}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "1"}, assertBody: jsonBody(`[{"message":"caf\ufffd"}]`),
		},
		{
			name: "trace", method: http.MethodGet, target: scenarioPath + "/trace",
			arrange: func(m *fixtureMocks) {
				m.ReadScenarioTrace.On("Execute", mock.Anything, executionusecase.ReadScenarioTraceRequest{ExecutionID: executionID, ScenarioID: scenarioID}).Return(&trace, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("trace.json"),
		},
	}
}

func TestScenarioController(t *testing.T) {
	runRoutes(t, scenarioRouteCases(t))
}
