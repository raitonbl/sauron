package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func executionRouteCases(t *testing.T) []routeCase {
	t.Helper()
	executions := sample[[]usecase.Execution](t, "execution-list.json")
	execution := sample[usecase.Execution](t, "execution.json")
	createBody := string(goldenFile(t, createBodyFixture))
	createRequest := sample[usecase.CreateExecutionRequest](t, createBodyFixture)
	patchBody := string(goldenFile(t, patchBodyFixture))
	cancelled := execution
	cancelled.State = cancelling
	withEvent := execution
	withEvent.EventID = eventID
	invalid := func(code string) error { return sampleError(t, code, usecase.ErrorKindInvalid) }
	conflict := func(code string) error { return sampleError(t, code, usecase.ErrorKindConflict) }
	return []routeCase{
		{
			name: "execution list", method: http.MethodGet, target: BasePath + "/execution?state=RUNNING&offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListExecutions.On("Execute", mock.Anything, usecase.ListExecutionsRequest{State: "RUNNING", Offset: 1, Limit: 1}).
					Return(&usecase.Page[usecase.Execution]{Items: executions, Total: len(executions), EventID: eventID}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("execution-list.json"),
		},
		{
			name: "execution create", method: http.MethodPost, target: BasePath + "/execution", body: createBody,
			arrange: func(m *fixtureMocks) {
				m.CreateExecution.On("Execute", mock.Anything, createRequest).Return(&execution, nil).Once()
			},
			wantStatus: http.StatusCreated, wantHeader: map[string]string{"Location": executionPath}, assertBody: goldenBody("execution.json"),
		},
		{
			name: "execution create, shape problems", method: http.MethodPost, target: BasePath + "/execution",
			body:       `{"collection":"features","maximumConcurrency":-1}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(requiredField("name"), fieldError("maximumConcurrency", usecase.CodeInvalidRequest, "must be at least 0")),
		},
		{
			name: "execution create, a member in two cases", method: http.MethodPost, target: BasePath + "/execution",
			body:       `{"name":"a","Name":"b","collection":"p"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: errorBody(codeInvalidBody),
		},
		{
			name: "execution create, an unknown member", method: http.MethodPost, target: BasePath + "/execution",
			body:       `{"name":"a","collection":"p","x":1}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: errorBody(codeInvalidBody),
		},
		{
			name: "execution create, a report directory", method: http.MethodPost, target: BasePath + "/execution",
			body:       `{"name":"a","collection":"p","reportDirectory":"r"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: errorBody(codeInvalidBody),
		},
		{
			name: "execution create, mixed problems", method: http.MethodPost, target: BasePath + "/execution", body: createBody,
			arrange: func(m *fixtureMocks) {
				m.CreateExecution.On("Execute", mock.Anything, createRequest).Return(nil, invalid(usecase.CodeInvalidRequest)).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/INVALID_REQUEST.json"),
		},
		{
			name: "execution create, conflicts only", method: http.MethodPost, target: BasePath + "/execution", body: createBody,
			arrange: func(m *fixtureMocks) {
				m.CreateExecution.On("Execute", mock.Anything, createRequest).Return(nil, conflict(usecase.CodeExecutionNameTaken)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/EXECUTION_NAME_TAKEN.json"),
		},
		{
			name: "execution create while stopping", method: http.MethodPost, target: BasePath + "/execution", body: createBody,
			arrange: func(m *fixtureMocks) {
				m.CreateExecution.On("Execute", mock.Anything, createRequest).
					Return(nil, sampleError(t, usecase.CodeShuttingDown, usecase.ErrorKindUnavailable)).Once()
			},
			wantStatus: http.StatusServiceUnavailable, assertBody: goldenBody("error/SHUTTING_DOWN.json"),
		},
		{
			name: "execution get", method: http.MethodGet, target: executionPath,
			arrange: func(m *fixtureMocks) {
				m.GetExecution.On("Execute", mock.Anything, usecase.GetExecutionRequest{ID: executionID}).Return(&withEvent, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("execution.json"),
		},
		{
			name: "execution get, unknown id", method: http.MethodGet, target: executionPath,
			arrange: func(m *fixtureMocks) {
				m.GetExecution.On("Execute", mock.Anything, usecase.GetExecutionRequest{ID: executionID}).
					Return(nil, sampleError(t, usecase.CodeNotFound, usecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: goldenBody("error/NOT_FOUND.json"),
		},
		{
			name: "patch to CANCELLING", method: http.MethodPatch, target: executionPath, body: patchBody,
			arrange: func(m *fixtureMocks) {
				m.CancelExecution.On("Execute", mock.Anything, usecase.CancelExecutionRequest{ID: executionID, State: cancelling}).Return(&cancelled, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("execution-cancelled.json"),
		},
		{
			name: "patch to CANCELLING again", method: http.MethodPatch, target: executionPath, body: patchBody,
			arrange: func(m *fixtureMocks) {
				m.CancelExecution.On("Execute", mock.Anything, usecase.CancelExecutionRequest{ID: executionID, State: cancelling}).Return(&cancelled, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: jsonBodyField("state", "CANCELLING"),
		},
		{
			name: "patch other members and another state", method: http.MethodPatch, target: executionPath, body: `{"state":"PASSED","name":"x"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(
				fieldError("name", codeAttributeNotPatchable, "only state can be changed"),
				fieldError("state", usecase.CodeInvalidStateTransition, "the state can only be changed to CANCELLING"),
			),
		},
		{
			name: "patch without state", method: http.MethodPatch, target: executionPath, body: `{}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(fieldError("state", usecase.CodeInvalidStateTransition, "the state can only be changed to CANCELLING")),
		},
		{
			name: "patch, not JSON", method: http.MethodPatch, target: executionPath, body: `state=CANCELLING`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: errorBody(codeInvalidBody),
		},
		{
			name: "patch a finished execution", method: http.MethodPatch, target: executionPath, body: patchBody,
			arrange: func(m *fixtureMocks) {
				m.CancelExecution.On("Execute", mock.Anything, usecase.CancelExecutionRequest{ID: executionID, State: cancelling}).
					Return(nil, conflict(usecase.CodeAlreadyFinished)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/ALREADY_FINISHED.json"),
		},
		{
			name: "delete", method: http.MethodDelete, target: executionPath,
			arrange: func(m *fixtureMocks) {
				m.DeleteExecution.On("Execute", mock.Anything, usecase.DeleteExecutionRequest{ID: executionID}).Return(&usecase.DeleteExecutionResult{}, nil).Once()
			},
			wantStatus: http.StatusNoContent,
			assertBody: func(t *testing.T, body []byte) { t.Helper(); assertGoldenBytes(t, "execution-delete.txt", body) },
		},
		{
			name: "delete a live execution", method: http.MethodDelete, target: executionPath,
			arrange: func(m *fixtureMocks) {
				m.DeleteExecution.On("Execute", mock.Anything, usecase.DeleteExecutionRequest{ID: executionID}).Return(nil, conflict(usecase.CodeNotFinished)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/NOT_FINISHED.json"),
		},
	}
}

func TestExecutionController(t *testing.T) {
	runRoutes(t, executionRouteCases(t))
}
