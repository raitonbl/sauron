package server

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	"github.com/raitonbl/sauron/cli/internal/console/server/rest"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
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
	return fx.Provide(func() appusecase.UseCase[R, O] { return m })
}

// Answers GET /info, panics with the secret on GET /execution/panic and opens an
// event stream that never yields; any other call fails the mock.
func useCaseOptions() fx.Option {
	info := &usecasemock.MockBasedUseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]{}
	info.On("Execute", mock.Anything, mock.Anything).Return(&consoleusecase.Info{Version: "1.0.0"}, nil)
	execution := &usecasemock.MockBasedUseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]{}
	execution.On("Execute", mock.Anything, executionusecase.GetExecutionRequest{ID: "panic"}).Run(func(mock.Arguments) {
		panic("boom " + testSecret)
	})
	events := &usecasemock.MockBasedUseCase[executionusecase.SubscribeEventsRequest, *executionusecase.SubscribeEventsResult]{}
	events.On("Execute", mock.Anything, mock.Anything).Return(&executionusecase.EventSubscription{Events: make(chan executionusecase.StreamEvent), Close: func() {}}, nil)
	return fx.Options(
		useCase(info),
		useCase(&usecasemock.MockBasedUseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.BrowseRepositoryRequest, *projectusecase.BrowseRepositoryResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListProjectTypesRequest, *executionusecase.ListProjectTypesResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.SaveProjectValuesRequest, *executionusecase.SaveProjectValuesResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListPresetScenariosRequest, *executionusecase.ListPresetScenariosResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult]{}),
		useCase(&usecasemock.MockBasedUseCase[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]{}),
		useCase(execution),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.WaitExecutionRequest, *executionusecase.WaitExecutionResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult]{}),
		useCase(&usecasemock.MockBasedUseCase[executionusecase.ReadScenarioTraceRequest, *executionusecase.ReadScenarioTraceResult]{}),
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
