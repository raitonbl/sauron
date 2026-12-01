package rest

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
)

var update = flag.Bool("update", false, "rewrite testdata/golden")

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

// got is compared indented by two and ended by a newline; -update rewrites testdata/golden/<name>.
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	v := jsontext.Value(append([]byte(nil), got...))
	require.NoError(t, v.Indent(jsontext.WithIndent("  ")))
	assertGoldenBytes(t, name, append(v, '\n'))
}

// As assertGolden, with got as it is.
func assertGoldenBytes(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", filepath.FromSlash(name))
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, got, 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// The value of every sensitive setting in the samples: only usecase.SettingEntry's
// MarshalJSON, and the mask on error texts, keep it out of a response.
const sensitiveMarker = "s3cr3t-marker"

func testMask(s string) string {
	return strings.ReplaceAll(s, sensitiveMarker, "***")
}

// Members the type does not have (href) are ignored.
func sample[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	require.NoError(t, json.Unmarshal(goldenFile(t, name), &v))
	return v
}

func goldenFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "golden", filepath.FromSlash(name)))
	require.NoError(t, err)
	return data
}

func sampleError(t *testing.T, code string, kind usecase.ErrorKind) error {
	t.Helper()
	e := sample[usecase.Error](t, "error/"+code+".json")
	e.Kind = kind
	return &e
}

func withSensitiveValues(entries []usecase.SettingEntry) []usecase.SettingEntry {
	for i := range entries {
		if entries[i].Sensitive {
			entries[i].Value = sensitiveMarker
		}
	}
	return entries
}

type fixtureMocks struct {
	GetInfo           *usecasemock.MockBasedUseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]
	GetConfiguration  *usecasemock.MockBasedUseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]
	ListPlugins       *usecasemock.MockBasedUseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]
	ListCollections   *usecasemock.MockBasedUseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]
	ListParameters    *usecasemock.MockBasedUseCase[usecase.ListCollectionParametersRequest, *usecase.ListCollectionParametersResult]
	ReadFile          *usecasemock.MockBasedUseCase[usecase.ReadCollectionFileRequest, *usecase.ReadCollectionFileResult]
	GetVocabulary     *usecasemock.MockBasedUseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]
	Validate          *usecasemock.MockBasedUseCase[usecase.ValidateRequest, *usecase.ValidateResult]
	ListExecutions    *usecasemock.MockBasedUseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]
	CreateExecution   *usecasemock.MockBasedUseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]
	GetExecution      *usecasemock.MockBasedUseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]
	CancelExecution   *usecasemock.MockBasedUseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]
	DeleteExecution   *usecasemock.MockBasedUseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]
	ListFeatures      *usecasemock.MockBasedUseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]
	ListScenarios     *usecasemock.MockBasedUseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]
	GetScenario       *usecasemock.MockBasedUseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]
	ReadScenarioLog   *usecasemock.MockBasedUseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]
	ReadScenarioTrace *usecasemock.MockBasedUseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]
	SubscribeEvents   *usecasemock.MockBasedUseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]
}

func (m *fixtureMocks) assertExpectations(t *testing.T) {
	t.Helper()
	m.GetInfo.AssertExpectations(t)
	m.GetConfiguration.AssertExpectations(t)
	m.ListPlugins.AssertExpectations(t)
	m.ListCollections.AssertExpectations(t)
	m.ListParameters.AssertExpectations(t)
	m.ReadFile.AssertExpectations(t)
	m.GetVocabulary.AssertExpectations(t)
	m.Validate.AssertExpectations(t)
	m.ListExecutions.AssertExpectations(t)
	m.CreateExecution.AssertExpectations(t)
	m.GetExecution.AssertExpectations(t)
	m.CancelExecution.AssertExpectations(t)
	m.DeleteExecution.AssertExpectations(t)
	m.ListFeatures.AssertExpectations(t)
	m.ListScenarios.AssertExpectations(t)
	m.GetScenario.AssertExpectations(t)
	m.ReadScenarioLog.AssertExpectations(t)
	m.ReadScenarioTrace.AssertExpectations(t)
	m.SubscribeEvents.AssertExpectations(t)
}

func useCase[R, O any](m *usecasemock.MockBasedUseCase[R, O]) fx.Option {
	return fx.Provide(func() usecase.UseCase[R, O] { return m })
}

func (m *fixtureMocks) options() fx.Option {
	return fx.Options(
		useCase(m.GetInfo), useCase(m.GetConfiguration), useCase(m.ListPlugins), useCase(m.ListCollections), useCase(m.ListParameters), useCase(m.ReadFile), useCase(m.GetVocabulary),
		useCase(m.Validate), useCase(m.ListExecutions), useCase(m.CreateExecution), useCase(m.GetExecution),
		useCase(m.CancelExecution), useCase(m.DeleteExecution), useCase(m.ListFeatures), useCase(m.ListScenarios),
		useCase(m.GetScenario), useCase(m.ReadScenarioLog), useCase(m.ReadScenarioTrace), useCase(m.SubscribeEvents),
	)
}

func newFixtureMocks() *fixtureMocks {
	return &fixtureMocks{
		GetInfo:           &usecasemock.MockBasedUseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]{},
		GetConfiguration:  &usecasemock.MockBasedUseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]{},
		ListPlugins:       &usecasemock.MockBasedUseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]{},
		ListCollections:   &usecasemock.MockBasedUseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]{},
		ListParameters:    &usecasemock.MockBasedUseCase[usecase.ListCollectionParametersRequest, *usecase.ListCollectionParametersResult]{},
		ReadFile:          &usecasemock.MockBasedUseCase[usecase.ReadCollectionFileRequest, *usecase.ReadCollectionFileResult]{},
		GetVocabulary:     &usecasemock.MockBasedUseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]{},
		Validate:          &usecasemock.MockBasedUseCase[usecase.ValidateRequest, *usecase.ValidateResult]{},
		ListExecutions:    &usecasemock.MockBasedUseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]{},
		CreateExecution:   &usecasemock.MockBasedUseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]{},
		GetExecution:      &usecasemock.MockBasedUseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]{},
		CancelExecution:   &usecasemock.MockBasedUseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]{},
		DeleteExecution:   &usecasemock.MockBasedUseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]{},
		ListFeatures:      &usecasemock.MockBasedUseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]{},
		ListScenarios:     &usecasemock.MockBasedUseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]{},
		GetScenario:       &usecasemock.MockBasedUseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]{},
		ReadScenarioLog:   &usecasemock.MockBasedUseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]{},
		ReadScenarioTrace: &usecasemock.MockBasedUseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]{},
		SubscribeEvents:   &usecasemock.MockBasedUseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]{},
	}
}

// Builds the API the way the server's graph does: through NewFxOption.
func newFixture(t *testing.T) (*API, *fixtureMocks) {
	t.Helper()
	m := newFixtureMocks()
	var api *API
	app := fx.New(fx.NopLogger, NewFxOption(), m.options(), fx.Populate(&api))
	require.NoError(t, app.Err())
	return api, m
}

// The rest package alone on an engine: no security middleware and no web app (server's tests cover them).
func newRESTOnlyRouter(t *testing.T, api *API) *gin.Engine {
	t.Helper()
	engine := gin.New()
	engine.Use(WriteErrors(testMask))
	api.Bind(engine.Group(BasePath))
	engine.NoRoute(api.NoRoute())
	return engine
}

const (
	executionID           = "01M8GP3TQRW088ZJQAN1ZWNZ86"
	scenarioID            = "01M8GP3WPC7BESTJQ5A2C701EV"
	failedScenarioID      = "01M8GP3WPB4Q2CE1D33DD7Z4HR"
	featureID             = "01M8GP3VQ0XV756EAVK8JAZM6J"
	eventID               = "01M8GP4A8E8P0B6KJ1Q9S5V3WX"
	executionPath         = BasePath + "/execution/" + executionID
	scenarioPath          = executionPath + "/scenario/" + scenarioID
	createBodyFixture     = "execution-create.json"
	patchBodyFixture      = "execution-patch.json"
	validationBodyFixture = "validation-request.json"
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

func jsonBodyField(name, want string) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var got map[string]any
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, want, got[name])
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

func invalidRequest(fields ...usecase.FieldError) func(t *testing.T, body []byte) {
	return errorBody(usecase.CodeInvalidRequest, fields...)
}

func fieldError(name, code, reason string) usecase.FieldError {
	return usecase.FieldError{Field: name, Code: code, Reason: reason}
}

func requiredField(name string) usecase.FieldError {
	return fieldError(name, usecase.CodeInvalidRequest, "is required")
}

func encodeVocabulary(t *testing.T, v *usecase.Vocabulary, format string) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, v.Encode(&buf, format))
	return buf.Bytes()
}

func sendRoute(t *testing.T, engine *gin.Engine, tt routeCase) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, routeRequest(t, tt))
	return w
}

func routeRequest(t *testing.T, tt routeCase) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, strings.NewReader(tt.body))
	r.Header.Set("Accept", tt.accept)
	return r
}

func runRoutes(t *testing.T, cases []routeCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, m := newFixture(t)
			tt.arrange(m)
			engine := newRESTOnlyRouter(t, api)

			// Act
			w := sendRoute(t, engine, tt)

			// Assert
			m.assertExpectations(t)
			require.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			for key, want := range tt.wantHeader {
				assert.Equal(t, want, w.Header().Get(key), key)
			}
			tt.assertBody(t, w.Body.Bytes())
			assertResponseFollowsOpenAPI(t, routeRequest(t, tt), w)
		})
	}
}

// What gin's Stream needs beyond httptest.ResponseRecorder: CloseNotify (without it
// the handler panics) and the body as it stood at each Flush.
type streamRecorder struct {
	*httptest.ResponseRecorder
	gone    chan bool
	flushed []string
}

func newStreamRecorder() *streamRecorder {
	return &streamRecorder{ResponseRecorder: httptest.NewRecorder(), gone: make(chan bool)}
}

func (r *streamRecorder) CloseNotify() <-chan bool {
	return r.gone
}

func (r *streamRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.flushed = append(r.flushed, r.Body.String())
}
