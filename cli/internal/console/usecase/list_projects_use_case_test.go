package usecase

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectmodel "github.com/raitonbl/sauron/cli/internal/project/model"
	projectmock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestListProjectsUseCase(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	summary := func(name string) projectmodel.Summary {
		return projectmodel.Summary{Project: execmodel.Project{Name: name, Kind: execmodel.ProjectKindLocal}, NumberOfFeatures: 2}
	}
	run := func(id, project string, state execmodel.ExecutionState, created time.Time) execmodel.ExecutionSnapshot {
		return execmodel.ExecutionSnapshot{ID: id, Project: project, State: state, CreationDate: created}
	}
	tests := []struct {
		name       string
		projects   []projectmodel.Summary
		executions []execmodel.ExecutionSnapshot
		req        ListProjectsRequest
		wantNames  []string
		wantTotal  int
		wantLatest map[string]string
		wantRuns   map[string]int
		wantKept   map[string]int
	}{
		{
			name:      "no executions",
			projects:  []projectmodel.Summary{summary("a"), summary("b")},
			wantNames: []string{"a", "b"}, wantTotal: 2,
		},
		{
			name:     "latest by creation and running count",
			projects: []projectmodel.Summary{summary("a"), summary("b")},
			executions: []execmodel.ExecutionSnapshot{
				run("1", "a", execmodel.ExecutionStateComplete, at),
				run("2", "a", execmodel.ExecutionStateRunning, at.Add(time.Minute)),
				run("3", "a", execmodel.ExecutionStateStarting, at.Add(-time.Minute)),
				run("4", "a", execmodel.ExecutionStateCancelling, at.Add(-2*time.Minute)),
				run("5", "other", execmodel.ExecutionStateRunning, at),
			},
			wantNames: []string{"a", "b"}, wantTotal: 2,
			wantLatest: map[string]string{"a": "2"}, wantRuns: map[string]int{"a": 3}, wantKept: map[string]int{"a": 4},
		},
		{
			name:       "a tie goes to the greater id",
			projects:   []projectmodel.Summary{summary("a")},
			executions: []execmodel.ExecutionSnapshot{run("1", "a", execmodel.ExecutionStateFailed, at), run("2", "a", execmodel.ExecutionStateFailed, at)},
			wantNames:  []string{"a"}, wantTotal: 1, wantLatest: map[string]string{"a": "2"}, wantKept: map[string]int{"a": 2},
		},
		{
			name:      "paged",
			projects:  []projectmodel.Summary{summary("a"), summary("b"), summary("c")},
			req:       ListProjectsRequest{PageRequest: appusecase.PageRequest{Offset: 1, Limit: 1}},
			wantNames: []string{"b"}, wantTotal: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &projectmock.MockBasedProjectService{}
			projects.On("List", t.Context()).Return(tt.projects, nil)
			executions := &execmock.MockBasedExecutionService{}
			executions.On("List").Return(tt.executions, "evt-7")
			uc := newListProjectsUseCase(projects, executions)

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			require.NoError(t, err)
			var names []string
			for _, item := range got.Items {
				names = append(names, item.Name)
				if id, ok := tt.wantLatest[item.Name]; ok {
					require.NotNil(t, item.LatestExecution, item.Name)
					assert.Equal(t, id, item.LatestExecution.ID, item.Name)
				} else {
					assert.Nil(t, item.LatestExecution, item.Name)
				}
				assert.Equal(t, tt.wantRuns[item.Name], item.NumberOfRunningExecutions, item.Name)
				assert.Equal(t, tt.wantKept[item.Name], item.NumberOfExecutions, item.Name)
				assert.Equal(t, 2, item.NumberOfFeatures)
			}
			assert.Equal(t, tt.wantNames, names)
			assert.Equal(t, tt.wantTotal, got.Total)
			assert.Equal(t, "evt-7", got.EventID)
		})
	}
}

func TestListProjectsUseCaseCarriesTheExecutionsShape(t *testing.T) {
	// Arrange
	projects := &projectmock.MockBasedProjectService{}
	projects.On("List", t.Context()).Return([]projectmodel.Summary{{Project: execmodel.Project{Name: "a", Tags: nil}}}, nil)
	snapshot := execmodel.ExecutionSnapshot{ID: "1", Project: "a", Commit: "0123abc", State: execmodel.ExecutionStateComplete}
	executions := &execmock.MockBasedExecutionService{}
	executions.On("List").Return([]execmodel.ExecutionSnapshot{snapshot}, "")
	uc := newListProjectsUseCase(projects, executions)

	// Act
	got, err := uc.Execute(t.Context(), ListProjectsRequest{})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, executionusecase.NewExecution(snapshot), *got.Items[0].LatestExecution)
	assert.Equal(t, []string{}, got.Items[0].Tags)
}

func TestListProjectsUseCaseRefusesWhenTheProjectsCannotBeListed(t *testing.T) {
	// Arrange
	boom := errors.New("boom")
	projects := &projectmock.MockBasedProjectService{}
	projects.On("List", t.Context()).Return(nil, boom)
	uc := newListProjectsUseCase(projects, &execmock.MockBasedExecutionService{})

	// Act
	_, err := uc.Execute(t.Context(), ListProjectsRequest{})

	// Assert
	assert.ErrorIs(t, err, boom)
}
