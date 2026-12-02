package usecase

import (
	"context"
	"errors"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

// shortcut: the contract's stubs fail with it until their use case is implemented.
var errNotImplemented = errors.New("console: not implemented")

type ListProjectsRequest struct {
	appusecase.PageRequest
}

// Its EventID is the ExecutionService's, so that the client resumes the event stream from it.
type ListProjectsResult = appusecase.Page[ProjectItem]

// Home's card of a project.
type ProjectItem struct {
	projectusecase.Project
	// The project's most recently created execution, running or finished.
	LatestExecution           *executionusecase.Execution `json:"latestExecution,omitempty"`
	NumberOfRunningExecutions int                         `json:"numberOfRunningExecutions"`
}

// Every project joined with its executions, through the services only.
func newListProjectsUseCase(projects projectservice.ProjectService, executions execservice.ExecutionService) appusecase.UseCase[ListProjectsRequest, *ListProjectsResult] {
	return appusecase.NewUseCase(func(context.Context, ListProjectsRequest) (*ListProjectsResult, error) {
		return nil, errNotImplemented
	})
}
