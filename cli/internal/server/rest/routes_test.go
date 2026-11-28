package rest

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const (
	executionID       = "01M8GP3TQRW088ZJQAN1ZWNZ86"
	scenarioID        = "01M8GP3WPC7BESTJQ5A2C701EV"
	failedScenarioID  = "01M8GP3WPB4Q2CE1D33DD7Z4HR"
	featureID         = "01M8GP3VQ0XV756EAVK8JAZM6J"
	eventID           = "01M8GP4A8E8P0B6KJ1Q9S5V3WX"
	executionPath     = BasePath + "/execution/" + executionID
	scenarioPath      = executionPath + "/scenario/" + scenarioID
	createBodyFixture = "execution-create.json"
)

type routeCase struct {
	name       string
	method     string
	target     string
	body       string
	accept     string
	arrange    func(m *fixtureMocks)
	wantStatus int
	wantHeader map[string]string
	assertBody func(t *testing.T, body []byte)
}

func goldenBody(name string) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		assertGolden(t, name, body)
	}
}

func exactBody(want []byte) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		assert.Equal(t, string(want), string(body))
	}
}

func jsonBody(want string) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		assert.JSONEq(t, want, string(body))
	}
}

func errorBody(code string, detail ...usecase.FieldError) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var got usecase.Error
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, code, got.Code)
		assert.Equal(t, detail, got.Detail)
	}
}

func encodeVocabulary(t *testing.T, v *usecase.Vocabulary, format string) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, v.Encode(&buf, format))
	return buf.Bytes()
}

func routeCases(t *testing.T) []routeCase {
	t.Helper()
	info := sample[usecase.Info](t, "info.json")
	entries := withSensitiveValues(sample[[]usecase.Entry](t, "configuration.json"))
	plugins := sample[[]usecase.Plugin](t, "plugin.json")
	for i := range plugins {
		plugins[i].Setting = withSensitiveValues(plugins[i].Setting)
	}
	vocabulary := sample[usecase.Vocabulary](t, "vocabulary.json")
	validationOK := sample[usecase.ValidateResult](t, "validation-ok.json")
	validationInvalid := sample[usecase.ValidateResult](t, "validation-invalid.json")
	executions := sample[[]usecase.Execution](t, "execution-list.json")
	execution := sample[usecase.Execution](t, "execution.json")
	createBody := string(goldenFile(t, createBodyFixture))
	createRequest := sample[usecase.CreateExecutionRequest](t, createBodyFixture)
	cancelled := execution
	cancelled.State = cancelling
	features := sample[[]usecase.Feature](t, "feature-list.json")
	scenarios := sample[[]usecase.Scenario](t, "scenario-list.json")
	scenario := sample[usecase.Scenario](t, "scenario.json")
	scenario.EventID = eventID
	failed := sample[usecase.Scenario](t, "scenario-failed.json")
	failed.EventID = eventID
	logEntries := sample[[]usecase.LogEntry](t, "log.json")
	trace := sample[usecase.Trace](t, "trace.json")
	withEvent := execution
	withEvent.EventID = eventID
	invalid := func(code string) error { return sampleError(t, code, usecase.ErrorKindInvalid) }
	conflict := func(code string) error { return sampleError(t, code, usecase.ErrorKindConflict) }
	notFoundPath := jsonBody(`{"code":"NOT_FOUND","reason":"no resource has this path"}`)
	invalidRequest := func(fields ...usecase.FieldError) func(t *testing.T, body []byte) {
		return errorBody(usecase.CodeInvalidRequest, fields...)
	}
	field := func(name, code, reason string) usecase.FieldError {
		return usecase.FieldError{Field: name, Code: code, Reason: reason}
	}
	required := func(name string) usecase.FieldError { return field(name, usecase.CodeInvalidRequest, "is required") }

	return []routeCase{
		{
			name: "info", method: http.MethodGet, target: BasePath + "/info",
			arrange: func(m *fixtureMocks) {
				m.GetInfo.On("Execute", mock.Anything, usecase.GetInfoRequest{}).Return(&info, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/json"}, assertBody: goldenBody("info.json"),
		},
		{
			name: "configuration", method: http.MethodGet, target: BasePath + "/configuration?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.GetConfiguration.On("Execute", mock.Anything, usecase.GetConfigurationRequest{PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Entry]{Items: entries, Total: 12}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "12", "X-Result-Count": fmt.Sprint(len(entries))},
			assertBody: goldenBody("configuration.json"),
		},
		{
			name: "configuration, bad paging", method: http.MethodGet, target: BasePath + "/configuration?limit=0&offset=x",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(
				field("offset", usecase.CodeInvalidRequest, "must be a whole number"),
				field("limit", usecase.CodeInvalidRequest, "must be at least 1"),
			),
		},
		{
			name: "plugin", method: http.MethodGet, target: BasePath + "/plugin?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListPlugins.On("Execute", mock.Anything, usecase.ListPluginsRequest{PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Plugin]{Items: plugins, Total: len(plugins)}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("plugin.json"),
		},
		{
			name: "vocabulary, JSON", method: http.MethodGet, target: BasePath + "/vocabulary", accept: "application/json",
			arrange: func(m *fixtureMocks) {
				m.Vocabulary.On("Execute", mock.Anything, usecase.VocabularyRequest{}).Return(&vocabulary, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/json"},
			assertBody: func(t *testing.T, body []byte) {
				t.Helper()
				exactBody(encodeVocabulary(t, &vocabulary, usecase.VocabularyFormatJSON))(t, body)
				assertGolden(t, "vocabulary.json", body)
			},
		},
		{
			name: "vocabulary, YAML", method: http.MethodGet, target: BasePath + "/vocabulary", accept: "application/yaml, */*",
			arrange: func(m *fixtureMocks) {
				m.Vocabulary.On("Execute", mock.Anything, usecase.VocabularyRequest{}).Return(&vocabulary, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/yaml"},
			assertBody: exactBody(encodeVocabulary(t, &vocabulary, usecase.VocabularyFormatYAML)),
		},
		{
			name: "validation, a valid collection", method: http.MethodPost, target: BasePath + "/validation", body: `{"path":"/home/dev/cli/features"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, usecase.ValidateRequest{Path: "/home/dev/cli/features"}).Return(&validationOK, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("validation-ok.json"),
		},
		{
			name: "validation, an invalid collection", method: http.MethodPost, target: BasePath + "/validation", body: `{"path":"/home/dev/cli/features"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, usecase.ValidateRequest{Path: "/home/dev/cli/features"}).Return(&validationInvalid, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("validation-invalid.json"),
		},
		{
			name: "validation, no path", method: http.MethodPost, target: BasePath + "/validation", body: `{}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(required("path")),
		},
		{
			name: "validation, unknown path", method: http.MethodPost, target: BasePath + "/validation", body: `{"path":"/home/dev/cli/featurs"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, usecase.ValidateRequest{Path: "/home/dev/cli/featurs"}).
					Return(nil, invalid(usecase.CodePathNotFound)).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/PATH_NOT_FOUND.json"),
		},
		{
			name: "execution list", method: http.MethodGet, target: BasePath + "/execution?state=RUNNING&offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListExecutions.On("Execute", mock.Anything, usecase.ListExecutionsRequest{State: "RUNNING", PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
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
			body:       `{"path":"/home/dev/cli/features","maximumConcurrency":-1}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(required("name"), field("maximumConcurrency", usecase.CodeInvalidRequest, "must be at least 0"), required("reportDirectory")),
		},
		{
			name: "execution create, a member in two cases", method: http.MethodPost, target: BasePath + "/execution",
			body:       `{"name":"a","Name":"b","path":"p","reportDirectory":"r"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: errorBody(codeInvalidBody),
		},
		{
			name: "execution create, an unknown member", method: http.MethodPost, target: BasePath + "/execution",
			body:       `{"name":"a","path":"p","reportDirectory":"r","x":1}`,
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
			name: "patch to CANCELLING", method: http.MethodPatch, target: executionPath, body: `{"state":"CANCELLING"}`,
			arrange: func(m *fixtureMocks) {
				m.CancelExecution.On("Execute", mock.Anything, usecase.CancelExecutionRequest{ID: executionID, State: cancelling}).Return(&cancelled, nil).Once()
			},
			wantStatus: http.StatusOK,
			assertBody: func(t *testing.T, body []byte) {
				t.Helper()
				jsonBodyField("state", "CANCELLING")(t, body)
				jsonBodyField("href", executionPath)(t, body)
			},
		},
		{
			name: "patch to CANCELLING again", method: http.MethodPatch, target: executionPath, body: `{"state":"CANCELLING"}`,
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
				field("name", codeAttributeNotPatchable, "only state can be changed"),
				field("state", usecase.CodeInvalidStateTransition, "the state can only be changed to CANCELLING"),
			),
		},
		{
			name: "patch without state", method: http.MethodPatch, target: executionPath, body: `{}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest,
			assertBody: invalidRequest(field("state", usecase.CodeInvalidStateTransition, "the state can only be changed to CANCELLING")),
		},
		{
			name: "patch, not JSON", method: http.MethodPatch, target: executionPath, body: `state=CANCELLING`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: errorBody(codeInvalidBody),
		},
		{
			name: "patch a finished execution", method: http.MethodPatch, target: executionPath, body: `{"state":"CANCELLING"}`,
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
			wantStatus: http.StatusNoContent, assertBody: exactBody(nil),
		},
		{
			name: "delete a live execution", method: http.MethodDelete, target: executionPath,
			arrange: func(m *fixtureMocks) {
				m.DeleteExecution.On("Execute", mock.Anything, usecase.DeleteExecutionRequest{ID: executionID}).Return(nil, conflict(usecase.CodeNotFinished)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/NOT_FINISHED.json"),
		},
		{
			name: "feature list", method: http.MethodGet, target: executionPath + "/feature?offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListFeatures.On("Execute", mock.Anything, usecase.ListFeaturesRequest{ExecutionID: executionID, PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Feature]{Items: features, Total: len(features), EventID: eventID}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("feature-list.json"),
		},
		{
			name: "scenario list", method: http.MethodGet, target: executionPath + "/scenario?featureId=" + featureID + "&state=FAILED&offset=1&limit=1",
			arrange: func(m *fixtureMocks) {
				m.ListScenarios.On("Execute", mock.Anything, usecase.ListScenariosRequest{ExecutionID: executionID, FeatureID: featureID, State: "FAILED", PageRequest: usecase.PageRequest{Offset: 1, Limit: 1}}).
					Return(&usecase.Page[usecase.Scenario]{Items: scenarios, Total: len(scenarios), EventID: eventID}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("scenario-list.json"),
		},
		{
			name: "scenario get, a running one", method: http.MethodGet, target: scenarioPath,
			arrange: func(m *fixtureMocks) {
				m.GetScenario.On("Execute", mock.Anything, usecase.GetScenarioRequest{ExecutionID: executionID, ScenarioID: scenarioID}).Return(&scenario, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("scenario.json"),
		},
		{
			name: "scenario get, a failed one", method: http.MethodGet, target: executionPath + "/scenario/" + failedScenarioID,
			arrange: func(m *fixtureMocks) {
				m.GetScenario.On("Execute", mock.Anything, usecase.GetScenarioRequest{ExecutionID: executionID, ScenarioID: failedScenarioID}).Return(&failed, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": eventID}, assertBody: goldenBody("scenario-failed.json"),
		},
		{
			name: "log", method: http.MethodGet, target: scenarioPath + "/log?offset=100&limit=50",
			arrange: func(m *fixtureMocks) {
				m.ReadScenarioLog.On("Execute", mock.Anything, usecase.ReadScenarioLogRequest{ExecutionID: executionID, ScenarioID: scenarioID, PageRequest: usecase.PageRequest{Offset: 100, Limit: 50}}).
					Return(&usecase.Page[usecase.LogEntry]{Items: logEntries, Total: 112}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Event-Id": "", "X-Total-Count": "112"}, assertBody: goldenBody("log.json"),
		},
		{
			name: "log, a line that is not UTF-8", method: http.MethodGet, target: scenarioPath + "/log",
			arrange: func(m *fixtureMocks) {
				m.ReadScenarioLog.On("Execute", mock.Anything, usecase.ReadScenarioLogRequest{ExecutionID: executionID, ScenarioID: scenarioID}).
					Return(&usecase.Page[usecase.LogEntry]{Items: []usecase.LogEntry{{Message: "caf\xe9"}}, Total: 1}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "1"}, assertBody: jsonBody(`[{"message":"caf\ufffd"}]`),
		},
		{
			name: "trace", method: http.MethodGet, target: scenarioPath + "/trace",
			arrange: func(m *fixtureMocks) {
				m.ReadScenarioTrace.On("Execute", mock.Anything, usecase.ReadScenarioTraceRequest{ExecutionID: executionID, ScenarioID: scenarioID}).Return(&trace, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("trace.json"),
		},
		{
			name: "unknown API path", method: http.MethodGet, target: BasePath + "/nope",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusNotFound, wantHeader: map[string]string{"Content-Type": "application/json"}, assertBody: notFoundPath,
		},
		{
			name: "a known path with another method", method: http.MethodPut, target: BasePath + "/info",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusNotFound, wantHeader: map[string]string{"Content-Type": "application/json"}, assertBody: notFoundPath,
		},
	}
}

func jsonBodyField(name, want string) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var got map[string]any
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, want, got[name])
	}
}

func sendRoute(t *testing.T, engine *gin.Engine, tt routeCase) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, strings.NewReader(tt.body))
	r.Header.Set("Accept", tt.accept)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, r)
	return w
}

func TestRoutes(t *testing.T) {
	for _, tt := range routeCases(t) {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc, m := newFixture(t)
			tt.arrange(m)
			engine := serve(t, uc)

			// Act
			w := sendRoute(t, engine, tt)

			// Assert
			m.assertExpectations(t)
			require.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			for key, want := range tt.wantHeader {
				assert.Equal(t, want, w.Header().Get(key), key)
			}
			tt.assertBody(t, w.Body.Bytes())
		})
	}
}

func TestNoRoutePassesOtherPaths(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		wantStatus int
		wantBody   string
		wantCalled bool
	}{
		{name: "a page path goes on", target: "/execution/01J", wantStatus: http.StatusOK, wantBody: "page", wantCalled: true},
		{name: "the root goes on", target: "/", wantStatus: http.StatusOK, wantBody: "page", wantCalled: true},
		{name: "a path that only starts like the API goes on", target: "/apis", wantStatus: http.StatusOK, wantBody: "page", wantCalled: true},
		{name: "an API path stops", target: BasePath + "/nope", wantStatus: http.StatusNotFound, wantBody: `{"code":"NOT_FOUND","reason":"no resource has this path"}`},
		{name: "the API root stops", target: "/api", wantStatus: http.StatusNotFound, wantBody: `{"code":"NOT_FOUND","reason":"no resource has this path"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			called := false
			engine := gin.New()
			engine.NoRoute(NoRoute(testMask), func(c *gin.Context) {
				called = true
				c.String(http.StatusOK, "page")
			})
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil)
			w := httptest.NewRecorder()

			// Act
			engine.ServeHTTP(w, r)

			// Assert
			assert.Equal(t, tt.wantCalled, called)
			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, tt.wantBody, w.Body.String())
		})
	}
}

// TestNoSensitiveValueInAnyResponse fails if a view re-declares Entry, if rest writes a setting by
// hand, or if the 500 path skips the mask.
func TestNoSensitiveValueInAnyResponse(t *testing.T) {
	tests := append(routeCases(t), routeCase{
		name: "a failure whose text holds a secret", method: http.MethodGet, target: BasePath + "/info",
		arrange: func(m *fixtureMocks) {
			m.GetInfo.On("Execute", mock.Anything, usecase.GetInfoRequest{}).Return(nil, errors.New("boom "+sensitiveMarker)).Once()
		},
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc, m := newFixture(t)
			tt.arrange(m)
			engine := serve(t, uc)

			// Act
			w := sendRoute(t, engine, tt)

			// Assert
			assert.NotContains(t, w.Body.String()+fmt.Sprint(w.Header()), sensitiveMarker)
		})
	}
}
