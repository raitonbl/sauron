package server

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/server/rest"
	"github.com/raitonbl/sauron/cli/internal/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
)

const testSecret = "s3cr3t"

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func testMask(s string) string {
	return strings.ReplaceAll(s, testSecret, "***")
}

// newFixture answers GET /info, panics with the secret on GET /execution/panic and opens an event
// stream that never yields; any other call fails the mock.
func newFixture() rest.UseCases {
	info := &usecasemock.MockBasedUseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]{}
	info.On("Execute", mock.Anything, mock.Anything).Return(&usecase.Info{Version: "1.0.0"}, nil)
	execution := &usecasemock.MockBasedUseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]{}
	execution.On("Execute", mock.Anything, usecase.GetExecutionRequest{ID: "panic"}).Run(func(mock.Arguments) {
		panic("boom " + testSecret)
	})
	events := &usecasemock.MockBasedUseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]{}
	events.On("Execute", mock.Anything, mock.Anything).Return(&usecase.EventSubscription{Events: make(chan usecase.StreamEvent), Close: func() {}}, nil)
	return rest.UseCases{
		GetInfo:           info,
		GetConfiguration:  &usecasemock.MockBasedUseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]{},
		ListPlugins:       &usecasemock.MockBasedUseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]{},
		Vocabulary:        &usecasemock.MockBasedUseCase[usecase.VocabularyRequest, *usecase.VocabularyResult]{},
		Validate:          &usecasemock.MockBasedUseCase[usecase.ValidateRequest, *usecase.ValidateResult]{},
		ListExecutions:    &usecasemock.MockBasedUseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]{},
		CreateExecution:   &usecasemock.MockBasedUseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]{},
		GetExecution:      execution,
		CancelExecution:   &usecasemock.MockBasedUseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]{},
		DeleteExecution:   &usecasemock.MockBasedUseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]{},
		ListFeatures:      &usecasemock.MockBasedUseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]{},
		ListScenarios:     &usecasemock.MockBasedUseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]{},
		GetScenario:       &usecasemock.MockBasedUseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]{},
		ReadScenarioLog:   &usecasemock.MockBasedUseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]{},
		ReadScenarioTrace: &usecasemock.MockBasedUseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]{},
		SubscribeEvents:   events,
	}
}
