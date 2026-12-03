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
	tests := []struct {
		name  string
		opts  []Option
		setup func(executions *execmock.MockBasedExecutionService)
	}{
		{name: "without options the executions of a vanished project stay"},
		{
			name: "with the vanished cleanup the executions of a vanished project are removed at start",
			opts: []Option{WithVanishedCleanup()},
			setup: func(executions *execmock.MockBasedExecutionService) {
				executions.On("List").Return([]execmodel.ExecutionSnapshot{{ID: "1", Project: "gone"}}, "event")
				executions.On("RemoveProject", "gone", mock.Anything).Return(nil)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var graph struct {
				fx.In
				Projects ProjectService
				Resolver execservice.ProjectResolver
			}
			executions := &execmock.MockBasedExecutionService{}
			if tt.setup != nil {
				tt.setup(executions)
			}
			app := fxtest.New(t,
				fx.Supply(config.Configuration{Home: arrangeProjects(t)}, zap.NewNop()),
				fx.Provide(func() execservice.ExecutionService { return executions }),
				NewFxOption(tt.opts...), fx.Populate(&graph))

			// Act
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Assert
			assert.NotNil(t, graph.Projects)
			assert.NotNil(t, graph.Resolver)
			executions.AssertExpectations(t)
		})
	}
}
