package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Projects ProjectService
		Resolver execservice.ProjectResolver
	}
	home := arrangeProjects(t)
	app := fxtest.New(t,
		fx.Supply(config.Configuration{Home: home}, zap.NewNop()),
		fx.Provide(func() execservice.ExecutionService { return &execmock.MockBasedExecutionService{} }),
		NewFxOption(), fx.Populate(&graph))

	// Act
	app.RequireStart()
	t.Cleanup(app.RequireStop)

	// Assert
	assert.NotNil(t, graph.Projects)
	assert.NotNil(t, graph.Resolver)
}

func TestNewVanishedCleanupFxOptionRunsAtStart(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	executions := &execmock.MockBasedExecutionService{}
	executions.On("List").Return([]execmodel.ExecutionSnapshot{{ID: "1", Project: "gone"}}, "event")
	executions.On("RemoveProject", "gone", mock.Anything).Return(nil)
	app := fxtest.New(t,
		fx.Supply(config.Configuration{Home: home}, zap.NewNop()),
		fx.Provide(func() execservice.ExecutionService { return executions }),
		NewFxOption(), NewVanishedCleanupFxOption())

	// Act
	app.RequireStart()
	t.Cleanup(app.RequireStop)

	// Assert
	executions.AssertCalled(t, "RemoveProject", "gone", mock.Anything)
}
