package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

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
	// The executions the scheduler keeps, the running ones included.
	NumberOfExecutions int `json:"numberOfExecutions"`
}

// Every project, in the service's order (by name), joined with its executions through the services only.
func newListProjectsUseCase(projects projectservice.ProjectService, executions execservice.ExecutionService) appusecase.UseCase[ListProjectsRequest, *ListProjectsResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req ListProjectsRequest) (*ListProjectsResult, error) {
		summaries, err := projects.List(ctx)
		if err != nil {
			return nil, err
		}
		snapshots, eventID := executions.List()
		latest, running, kept := latestAndRunning(snapshots)
		all := make([]ProjectItem, len(summaries))
		for i, p := range summaries {
			all[i] = ProjectItem{Project: projectusecase.NewProject(p), NumberOfRunningExecutions: running[p.Name], NumberOfExecutions: kept[p.Name]}
			if l, ok := latest[p.Name]; ok {
				e := executionusecase.NewExecution(l)
				all[i].LatestExecution = &e
			}
		}
		return appusecase.NewPage(all, req.PageRequest, eventID), nil
	})
}

// Each project's most recently created execution (the greater id on a tie), how many of its executions are unfinished
// and how many it has.
func latestAndRunning(snapshots []execmodel.ExecutionSnapshot) (latest map[string]execmodel.ExecutionSnapshot, running, kept map[string]int) {
	latest, running, kept = map[string]execmodel.ExecutionSnapshot{}, map[string]int{}, map[string]int{}
	for _, s := range snapshots {
		kept[s.Project]++
		if !s.State.Finished() {
			running[s.Project]++
		}
		if l, ok := latest[s.Project]; !ok || s.CreationDate.After(l.CreationDate) || s.CreationDate.Equal(l.CreationDate) && s.ID > l.ID {
			latest[s.Project] = s
		}
	}
	return latest, running, kept
}
