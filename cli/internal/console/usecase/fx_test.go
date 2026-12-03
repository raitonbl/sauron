package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
	projectmock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Info          appusecase.UseCase[GetInfoRequest, *GetInfoResult]
		Configuration appusecase.UseCase[GetConfigurationRequest, *GetConfigurationResult]
		Projects      appusecase.UseCase[ListProjectsRequest, *ListProjectsResult]
	}
	app := fxtest.New(t,
		fx.Supply(config.BuildInfo{}, config.Configuration{}, &config.SecretMask{}),
		fx.Provide(
			func() projectservice.ProjectService { return &projectmock.MockBasedProjectService{} },
			func() execservice.ExecutionService { return &execmock.MockBasedExecutionService{} },
		),
		NewFxOption(), fx.Populate(&graph))

	// Act
	app.RequireStart()
	t.Cleanup(app.RequireStop)

	// Assert
	assert.NotNil(t, graph.Info)
	assert.NotNil(t, graph.Configuration)
	assert.NotNil(t, graph.Projects)
}
