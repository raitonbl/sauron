package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Get    appusecase.UseCase[GetProjectRequest, *GetProjectResult]
		Add    appusecase.UseCase[AddProjectRequest, *AddProjectResult]
		Update appusecase.UseCase[UpdateProjectRequest, *UpdateProjectResult]
		Remove appusecase.UseCase[RemoveProjectRequest, *RemoveProjectResult]
		Fetch  appusecase.UseCase[FetchProjectRequest, *FetchProjectResult]
		File   appusecase.UseCase[ReadProjectFileRequest, *ReadProjectFileResult]
		Browse appusecase.UseCase[BrowseRepositoryRequest, *BrowseRepositoryResult]
	}
	app := fxtest.New(t,
		fx.Supply(&config.SecretMask{}),
		fx.Provide(func() service.ProjectService { return &servicemock.MockBasedProjectService{} }),
		NewFxOption(), fx.Populate(&graph))

	// Act
	app.RequireStart()
	t.Cleanup(app.RequireStop)

	// Assert
	assert.NotNil(t, graph.Get)
	assert.NotNil(t, graph.Add)
	assert.NotNil(t, graph.Update)
	assert.NotNil(t, graph.Remove)
	assert.NotNil(t, graph.Fetch)
	assert.NotNil(t, graph.File)
	assert.NotNil(t, graph.Browse)
}
