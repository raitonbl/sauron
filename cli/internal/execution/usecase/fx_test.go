package usecase

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/discovery"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/service/scheduler"
)

// What run needs to build its providers.
var githubRepository = config.Repository{Kind: config.KindGitHub, Token: "t"}

func TestNewFxOption(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Plugins    appusecase.UseCase[ListPluginsRequest, *ListPluginsResult]
		Parameters appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult]
		Types      appusecase.UseCase[ListProjectTypesRequest, *ListProjectTypesResult]
		Create     appusecase.UseCase[CreateExecutionRequest, *CreateExecutionResult]
		List       appusecase.UseCase[ListExecutionsRequest, *ListExecutionsResult]
		Get        appusecase.UseCase[GetExecutionRequest, *GetExecutionResult]
		Wait       appusecase.UseCase[WaitExecutionRequest, *WaitExecutionResult]
		Cancel     appusecase.UseCase[CancelExecutionRequest, *CancelExecutionResult]
		Delete     appusecase.UseCase[DeleteExecutionRequest, *DeleteExecutionResult]
		Features   appusecase.UseCase[ListFeaturesRequest, *ListFeaturesResult]
		Scenarios  appusecase.UseCase[ListScenariosRequest, *ListScenariosResult]
		Scenario   appusecase.UseCase[GetScenarioRequest, *GetScenarioResult]
		Log        appusecase.UseCase[ReadScenarioLogRequest, *ReadScenarioLogResult]
		Trace      appusecase.UseCase[ReadScenarioTraceRequest, *ReadScenarioTraceResult]
		Subscribe  appusecase.UseCase[SubscribeEventsRequest, *SubscribeEventsResult]
		Validate   appusecase.UseCase[ValidateRequest, *ValidateResult]
		Vocabulary appusecase.UseCase[GetVocabularyRequest, *GetVocabularyResult]
		Run        appusecase.UseCase[RunRequest, RunResult]
		Encode     service.APIEventEncoder
	}
	app := fxtest.New(t, baseGraph(config.Configuration{Repository: githubRepository}),
		integration.NewFxOption(), plugin.NewFxOption(), discovery.NewFxOption(), scheduler.NewFxOption(), fx.Provide(func() service.Runner { return &servicemock.MockBasedRunner{} }),
		fx.Provide(func() service.ProjectResolver { return &servicemock.MockBasedProjectResolver{} }),
		NewFxOption(), fx.Populate(&graph))
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	deleted := model.ExecutionChange{Kind: model.ExecutionDeleted, Execution: model.ExecutionSnapshot{ID: "X"}}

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
	validate := func() any { return new(appusecase.UseCase[ValidateRequest, *ValidateResult]) }
	run := func() any { return new(appusecase.UseCase[RunRequest, RunResult]) }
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
