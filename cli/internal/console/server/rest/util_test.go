package rest

import (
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

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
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

// The value of every sensitive setting in the samples: only appusecase.SettingEntry's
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

func sampleError(t *testing.T, code string, kind appusecase.ErrorKind) error {
	t.Helper()
	e := sample[appusecase.Error](t, "error/"+code+".json")
	e.Kind = kind
	// The use cases refuse with their own validation type, which the generic decode would leave a map.
	var typed struct {
		Validation *executionusecase.ValidateResult `json:"validation"`
	}
	require.NoError(t, json.Unmarshal(goldenFile(t, "error/"+code+".json"), &typed))
	if typed.Validation != nil {
		e.Validation = typed.Validation
	}
	return &e
}

func withSensitiveValues(entries []appusecase.SettingEntry) []appusecase.SettingEntry {
	for i := range entries {
		if entries[i].Sensitive {
			entries[i].Value = sensitiveMarker
		}
	}
	return entries
}

type fixtureMocks struct {
	GetInfo           *usecasemock.MockBasedUseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]
	GetConfiguration  *usecasemock.MockBasedUseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]
	ListPlugins       *usecasemock.MockBasedUseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]
	ListProjects      *usecasemock.MockBasedUseCase[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult]
	AddProject        *usecasemock.MockBasedUseCase[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult]
	GetProject        *usecasemock.MockBasedUseCase[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult]
	UpdateProject     *usecasemock.MockBasedUseCase[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult]
	RemoveProject     *usecasemock.MockBasedUseCase[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult]
	FetchProject      *usecasemock.MockBasedUseCase[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult]
	BrowseRepository  *usecasemock.MockBasedUseCase[projectusecase.BrowseRepositoryRequest, *projectusecase.BrowseRepositoryResult]
	ListParameters    *usecasemock.MockBasedUseCase[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult]
	ListTypes         *usecasemock.MockBasedUseCase[executionusecase.ListProjectTypesRequest, *executionusecase.ListProjectTypesResult]
	SaveValues        *usecasemock.MockBasedUseCase[executionusecase.SaveProjectValuesRequest, *executionusecase.SaveProjectValuesResult]
	ListPresets       *usecasemock.MockBasedUseCase[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult]
	PresetScenarios   *usecasemock.MockBasedUseCase[executionusecase.ListPresetScenariosRequest, *executionusecase.ListPresetScenariosResult]
	CreatePreset      *usecasemock.MockBasedUseCase[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult]
	UpdatePreset      *usecasemock.MockBasedUseCase[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult]
	RemovePreset      *usecasemock.MockBasedUseCase[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult]
	ReadFile          *usecasemock.MockBasedUseCase[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult]
	GetVocabulary     *usecasemock.MockBasedUseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]
	Validate          *usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
	ListExecutions    *usecasemock.MockBasedUseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]
	CreateExecution   *usecasemock.MockBasedUseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
	GetExecution      *usecasemock.MockBasedUseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	CancelExecution   *usecasemock.MockBasedUseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
	DeleteExecution   *usecasemock.MockBasedUseCase[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult]
	ListFeatures      *usecasemock.MockBasedUseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]
	ListScenarios     *usecasemock.MockBasedUseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	GetScenario       *usecasemock.MockBasedUseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	ReadScenarioLog   *usecasemock.MockBasedUseCase[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult]
	ReadScenarioTrace *usecasemock.MockBasedUseCase[executionusecase.ReadScenarioTraceRequest, *executionusecase.ReadScenarioTraceResult]
	SubscribeEvents   *usecasemock.MockBasedUseCase[executionusecase.SubscribeEventsRequest, *executionusecase.SubscribeEventsResult]
}

func (m *fixtureMocks) assertExpectations(t *testing.T) {
	t.Helper()
	m.GetInfo.AssertExpectations(t)
	m.GetConfiguration.AssertExpectations(t)
	m.ListPlugins.AssertExpectations(t)
	m.ListProjects.AssertExpectations(t)
	m.AddProject.AssertExpectations(t)
	m.GetProject.AssertExpectations(t)
	m.UpdateProject.AssertExpectations(t)
	m.RemoveProject.AssertExpectations(t)
	m.FetchProject.AssertExpectations(t)
	m.BrowseRepository.AssertExpectations(t)
	m.ListParameters.AssertExpectations(t)
	m.ListTypes.AssertExpectations(t)
	m.SaveValues.AssertExpectations(t)
	m.ListPresets.AssertExpectations(t)
	m.PresetScenarios.AssertExpectations(t)
	m.CreatePreset.AssertExpectations(t)
	m.UpdatePreset.AssertExpectations(t)
	m.RemovePreset.AssertExpectations(t)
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
	return fx.Provide(func() appusecase.UseCase[R, O] { return m })
}

func (m *fixtureMocks) options() fx.Option {
	return fx.Options(
		useCase(m.GetInfo), useCase(m.GetConfiguration), useCase(m.ListPlugins), useCase(m.ListProjects), useCase(m.AddProject), useCase(m.GetProject), useCase(m.UpdateProject), useCase(m.RemoveProject), useCase(m.FetchProject), useCase(m.BrowseRepository), useCase(m.ListParameters), useCase(m.ListTypes), useCase(m.SaveValues), useCase(m.ListPresets), useCase(m.PresetScenarios), useCase(m.CreatePreset), useCase(m.UpdatePreset), useCase(m.RemovePreset), useCase(m.ReadFile), useCase(m.GetVocabulary),
		useCase(m.Validate), useCase(m.ListExecutions), useCase(m.CreateExecution), useCase(m.GetExecution),
		useCase(m.CancelExecution), useCase(m.DeleteExecution), useCase(m.ListFeatures), useCase(m.ListScenarios),
		useCase(m.GetScenario), useCase(m.ReadScenarioLog), useCase(m.ReadScenarioTrace), useCase(m.SubscribeEvents),
	)
}

func newFixtureMocks() *fixtureMocks {
	return &fixtureMocks{
		GetInfo:           &usecasemock.MockBasedUseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]{},
		GetConfiguration:  &usecasemock.MockBasedUseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]{},
		ListPlugins:       &usecasemock.MockBasedUseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]{},
		ListProjects:      &usecasemock.MockBasedUseCase[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult]{},
		AddProject:        &usecasemock.MockBasedUseCase[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult]{},
		GetProject:        &usecasemock.MockBasedUseCase[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult]{},
		UpdateProject:     &usecasemock.MockBasedUseCase[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult]{},
		RemoveProject:     &usecasemock.MockBasedUseCase[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult]{},
		FetchProject:      &usecasemock.MockBasedUseCase[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult]{},
		BrowseRepository:  &usecasemock.MockBasedUseCase[projectusecase.BrowseRepositoryRequest, *projectusecase.BrowseRepositoryResult]{},
		ListParameters:    &usecasemock.MockBasedUseCase[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult]{},
		ListTypes:         &usecasemock.MockBasedUseCase[executionusecase.ListProjectTypesRequest, *executionusecase.ListProjectTypesResult]{},
		SaveValues:        &usecasemock.MockBasedUseCase[executionusecase.SaveProjectValuesRequest, *executionusecase.SaveProjectValuesResult]{},
		ListPresets:       &usecasemock.MockBasedUseCase[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult]{},
		PresetScenarios:   &usecasemock.MockBasedUseCase[executionusecase.ListPresetScenariosRequest, *executionusecase.ListPresetScenariosResult]{},
		CreatePreset:      &usecasemock.MockBasedUseCase[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult]{},
		UpdatePreset:      &usecasemock.MockBasedUseCase[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult]{},
		RemovePreset:      &usecasemock.MockBasedUseCase[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult]{},
		ReadFile:          &usecasemock.MockBasedUseCase[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult]{},
		GetVocabulary:     &usecasemock.MockBasedUseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]{},
		Validate:          &usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{},
		ListExecutions:    &usecasemock.MockBasedUseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]{},
		CreateExecution:   &usecasemock.MockBasedUseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]{},
		GetExecution:      &usecasemock.MockBasedUseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]{},
		CancelExecution:   &usecasemock.MockBasedUseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]{},
		DeleteExecution:   &usecasemock.MockBasedUseCase[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult]{},
		ListFeatures:      &usecasemock.MockBasedUseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]{},
		ListScenarios:     &usecasemock.MockBasedUseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]{},
		GetScenario:       &usecasemock.MockBasedUseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]{},
		ReadScenarioLog:   &usecasemock.MockBasedUseCase[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult]{},
		ReadScenarioTrace: &usecasemock.MockBasedUseCase[executionusecase.ReadScenarioTraceRequest, *executionusecase.ReadScenarioTraceResult]{},
		SubscribeEvents:   &usecasemock.MockBasedUseCase[executionusecase.SubscribeEventsRequest, *executionusecase.SubscribeEventsResult]{},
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

func errorBody(code string, detail ...appusecase.FieldError) func(t *testing.T, body []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var got appusecase.Error
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, code, got.Code)
		assert.Equal(t, detail, got.Detail)
	}
}

func invalidRequest(fields ...appusecase.FieldError) func(t *testing.T, body []byte) {
	return errorBody(appusecase.CodeInvalidRequest, fields...)
}

func fieldError(name, code, reason string) appusecase.FieldError {
	return appusecase.FieldError{Field: name, Code: code, Reason: reason}
}

func requiredField(name string) appusecase.FieldError {
	return fieldError(name, appusecase.CodeInvalidRequest, "is required")
}

func encodeVocabulary(t *testing.T, v *executionusecase.Vocabulary, format string) []byte {
	t.Helper()
	b, err := v.Encode(format)
	require.NoError(t, err)
	return b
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
