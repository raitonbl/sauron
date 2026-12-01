package web

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
	"github.com/raitonbl/sauron/cli/internal/web/rest"
)

const testSecret = "s3cr3t"

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func testMask(s string) string {
	return strings.ReplaceAll(s, testSecret, "***")
}

func useCase[R, O any](m *usecasemock.MockBasedUseCase[R, O]) fx.Option {
	return fx.Provide(func() usecase.UseCase[R, O] { return m })
}

// Answers GET /info, panics with the secret on GET /execution/panic and opens an
// event stream that never yields; any other call fails the mock.
func useCaseOptions() fx.Option {
	info := &usecasemock.MockBasedUseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]{}
	info.On("Execute", mock.Anything, mock.Anything).Return(&usecase.Info{Version: "1.0.0"}, nil)
	execution := &usecasemock.MockBasedUseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]{}
	execution.On("Execute", mock.Anything, usecase.GetExecutionRequest{ID: "panic"}).Run(func(mock.Arguments) {
		panic("boom " + testSecret)
	})
	events := &usecasemock.MockBasedUseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]{}
	events.On("Execute", mock.Anything, mock.Anything).Return(&usecase.EventSubscription{Events: make(chan usecase.StreamEvent), Close: func() {}}, nil)
	return fx.Options(
		useCase(info),
		useCase(&usecasemock.MockBasedUseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ListCollectionParametersRequest, *usecase.ListCollectionParametersResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ReadCollectionFileRequest, *usecase.ReadCollectionFileResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ValidateRequest, *usecase.ValidateResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]{}),
		useCase(execution),
		useCase(&usecasemock.MockBasedUseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]{}),
		useCase(&usecasemock.MockBasedUseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]{}),
		useCase(events),
	)
}

func newFixture(t *testing.T) *rest.API {
	t.Helper()
	var api *rest.API
	app := fx.New(fx.NopLogger, rest.NewFxOption(), useCaseOptions(), fx.Populate(&api))
	require.NoError(t, app.Err())
	return api
}
