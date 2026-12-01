package usecase

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
)

// What run needs to build its providers.
var githubRepository = config.Repository{Kind: config.KindGitHub, Token: "t"}

func TestNewFxOption(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Info          UseCase[GetInfoRequest, *GetInfoResult]
		Configuration UseCase[GetConfigurationRequest, *GetConfigurationResult]
		Plugins       UseCase[ListPluginsRequest, *ListPluginsResult]
		Collections   UseCase[ListCollectionsRequest, *ListCollectionsResult]
		Parameters    UseCase[ListCollectionParametersRequest, *ListCollectionParametersResult]
		File          UseCase[ReadCollectionFileRequest, *ReadCollectionFileResult]
		Create        UseCase[CreateExecutionRequest, *CreateExecutionResult]
		List          UseCase[ListExecutionsRequest, *ListExecutionsResult]
		Get           UseCase[GetExecutionRequest, *GetExecutionResult]
		Cancel        UseCase[CancelExecutionRequest, *CancelExecutionResult]
		Delete        UseCase[DeleteExecutionRequest, *DeleteExecutionResult]
		Features      UseCase[ListFeaturesRequest, *ListFeaturesResult]
		Scenarios     UseCase[ListScenariosRequest, *ListScenariosResult]
		Scenario      UseCase[GetScenarioRequest, *GetScenarioResult]
		Log           UseCase[ReadScenarioLogRequest, *ReadScenarioLogResult]
		Trace         UseCase[ReadScenarioTraceRequest, *ReadScenarioTraceResult]
		Subscribe     UseCase[SubscribeEventsRequest, *SubscribeEventsResult]
		Validate      UseCase[ValidateRequest, *ValidateResult]
		Vocabulary    UseCase[GetVocabularyRequest, *GetVocabularyResult]
		Run           UseCase[RunRequest, RunResult]
		Encode        service.APIEventEncoder
	}
	app := fxtest.New(t, baseGraph(config.Configuration{Repository: githubRepository}),
		integration.NewFxOption(), plugin.NewFxOption(), discovery.NewFxOption(), scheduler.NewFxOption(), fx.Provide(func() service.Runner { return &servicemock.MockBasedRunner{} }),
		NewFxOption(), fx.Populate(&graph))
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	deleted := service.ExecutionChange{Kind: service.ExecutionDeleted, Execution: service.ExecutionSnapshot{ID: "X"}}

	// Act
	got := graph.Encode(deleted)

	// Assert
	assert.Equal(t, eventTypeExecutionDelete, got.Type)
}

func TestNewFxOptionResolvesLazily(t *testing.T) {
	spy := func(built *atomic.Bool) []fx.Option {
		return []fx.Option{fx.Provide(func() service.ExecutionService {
			built.Store(true)
			return &servicemock.MockBasedExecutionService{}
		})}
	}
	validate := func() any { return new(UseCase[ValidateRequest, *ValidateResult]) }
	run := func() any { return new(UseCase[RunRequest, RunResult]) }
	tests := []struct {
		name      string
		extra     func(built *atomic.Bool) []fx.Option
		target    func() any
		wantBuilt bool
	}{
		{"validate starts with no execution service in the graph", func(*atomic.Bool) []fx.Option { return nil }, validate, false},
		{"validate never builds the run use case's execution service", spy, validate, false},
		{"the run use case builds it when asked", spy, run, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var built atomic.Bool
			opts := []fx.Option{
				baseGraph(config.Configuration{Repository: githubRepository}),
				integration.NewFxOption(), plugin.NewFxOption(), discovery.NewFxOption(), NewFxOption(),
				fx.Options(tt.extra(&built)...),
				fx.Populate(tt.target()),
			}

			// Act
			app := fxtest.New(t, opts...)
			app.RequireStart()
			app.RequireStop()

			// Assert
			assert.Equal(t, tt.wantBuilt, built.Load())
		})
	}
}
