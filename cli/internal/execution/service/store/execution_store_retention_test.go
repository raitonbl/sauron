package store

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func finishedAgo(project, id string, ago time.Duration) model.ExecutionSnapshot {
	return model.ExecutionSnapshot{ID: id, Project: project, State: model.ExecutionStateComplete, CompletionDate: testNow.Add(-ago)}
}

func running(project, id string) model.ExecutionSnapshot {
	return model.ExecutionSnapshot{ID: id, Project: project, State: model.ExecutionStateRunning}
}

func TestExpired(t *testing.T) {
	cache := config.ExecutionCache{NumberOfRecords: 2, MaximumDuration: 72 * time.Hour}
	tests := []struct {
		name       string
		executions []model.ExecutionSnapshot
		want       []string
	}{
		{name: "nothing kept", executions: nil, want: nil},
		{
			name:       "within both limits",
			executions: []model.ExecutionSnapshot{finishedAgo("alpha", "a", time.Hour), finishedAgo("alpha", "b", 2*time.Hour)},
			want:       nil,
		},
		{
			name: "beyond the newest the count allows",
			executions: []model.ExecutionSnapshot{
				finishedAgo("alpha", "old", 3*time.Hour), finishedAgo("alpha", "new", time.Hour), finishedAgo("alpha", "mid", 2*time.Hour),
			},
			want: []string{"old"},
		},
		{
			name:       "finished longer ago than the duration",
			executions: []model.ExecutionSnapshot{finishedAgo("alpha", "a", time.Hour), finishedAgo("alpha", "b", 73*time.Hour)},
			want:       []string{"b"},
		},
		{
			name:       "finished exactly the duration ago is kept",
			executions: []model.ExecutionSnapshot{finishedAgo("alpha", "a", 72*time.Hour)},
			want:       nil,
		},
		{
			name: "running executions never count and are never removed",
			executions: []model.ExecutionSnapshot{
				running("alpha", "r1"), running("alpha", "r2"), running("alpha", "r3"),
				finishedAgo("alpha", "a", time.Hour), finishedAgo("alpha", "b", 2*time.Hour),
			},
			want: nil,
		},
		{
			name: "each project has its own limits",
			executions: []model.ExecutionSnapshot{
				finishedAgo("alpha", "a1", time.Hour), finishedAgo("alpha", "a2", 2*time.Hour),
				finishedAgo("beta", "b1", time.Hour), finishedAgo("beta", "b2", 2*time.Hour), finishedAgo("beta", "b3", 3*time.Hour),
			},
			want: []string{"b3"},
		},
		{
			name: "a tie keeps the lower id",
			executions: []model.ExecutionSnapshot{
				finishedAgo("alpha", "c", time.Hour), finishedAgo("alpha", "a", time.Hour), finishedAgo("alpha", "b", time.Hour),
			},
			want: []string{"c"},
		},
		{
			name: "both limits at once",
			executions: []model.ExecutionSnapshot{
				finishedAgo("alpha", "a", time.Hour), finishedAgo("alpha", "b", 80*time.Hour), finishedAgo("alpha", "c", 90*time.Hour),
			},
			want: []string{"b", "c"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := tt.executions

			// Act
			got := Expired(executions, cache, testNow)

			// Assert
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}
