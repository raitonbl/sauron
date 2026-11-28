package rest

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
)

var update = flag.Bool("update", false, "rewrite testdata/golden")

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

// assertGolden compares got, indented by two spaces and ended by a newline, byte for byte with
// testdata/golden/<name>, or writes it there under -update.
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	v := jsontext.Value(append([]byte(nil), got...))
	require.NoError(t, v.Indent(jsontext.WithIndent("  ")))
	assertGoldenBytes(t, name, append(v, '\n'))
}

// assertGoldenBytes compares got as it is, byte for byte, with testdata/golden/<name>, or writes it there under -update.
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

// sensitiveMarker is the value of every sensitive setting in the samples: only usecase.Entry's
// MarshalJSON, and the mask on error texts, keep it out of a response.
const sensitiveMarker = "s3cr3t-marker"

func testMask(s string) string {
	return strings.ReplaceAll(s, sensitiveMarker, "***")
}

// sample decodes testdata/golden/<name>, the §4.2 example, into the use case's type; members the
// type does not have (href) are ignored.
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

// withSensitiveValues gives every sensitive entry the marker as its value.
func withSensitiveValues(entries []usecase.Entry) []usecase.Entry {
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
	Vocabulary        *usecasemock.MockBasedUseCase[usecase.VocabularyRequest, *usecase.VocabularyResult]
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

// assertExpectations fails for an expected call that did not happen; an unexpected call panics in the mock.
func (m *fixtureMocks) assertExpectations(t *testing.T) {
	t.Helper()
	m.GetInfo.AssertExpectations(t)
	m.GetConfiguration.AssertExpectations(t)
	m.ListPlugins.AssertExpectations(t)
	m.Vocabulary.AssertExpectations(t)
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

func newFixture(t *testing.T) (UseCases, *fixtureMocks) {
	t.Helper()
	m := &fixtureMocks{
		GetInfo:           &usecasemock.MockBasedUseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]{},
		GetConfiguration:  &usecasemock.MockBasedUseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]{},
		ListPlugins:       &usecasemock.MockBasedUseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]{},
		Vocabulary:        &usecasemock.MockBasedUseCase[usecase.VocabularyRequest, *usecase.VocabularyResult]{},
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
	uc := UseCases{
		GetInfo: m.GetInfo, GetConfiguration: m.GetConfiguration, ListPlugins: m.ListPlugins, Vocabulary: m.Vocabulary,
		Validate: m.Validate, ListExecutions: m.ListExecutions, CreateExecution: m.CreateExecution,
		GetExecution: m.GetExecution, CancelExecution: m.CancelExecution, DeleteExecution: m.DeleteExecution,
		ListFeatures: m.ListFeatures, ListScenarios: m.ListScenarios, GetScenario: m.GetScenario,
		ReadScenarioLog: m.ReadScenarioLog, ReadScenarioTrace: m.ReadScenarioTrace, SubscribeEvents: m.SubscribeEvents,
	}
	return uc, m
}

// serve is rest alone on an engine: no security middleware and no web app (server's tests cover them).
func serve(t *testing.T, uc UseCases) *gin.Engine {
	t.Helper()
	engine := gin.New()
	Register(engine.Group(BasePath), uc, testMask)
	engine.NoRoute(NoRoute(testMask))
	return engine
}

// streamRecorder is what gin's Stream needs beyond httptest.ResponseRecorder: CloseNotify (without it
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
