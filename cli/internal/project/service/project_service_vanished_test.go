package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

var noThen = mock.MatchedBy(func(then func() error) bool { return then == nil })

func TestProjectServiceRemovesTheExecutionsOfVanishedProjects(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	executions := &execmock.MockBasedExecutionService{}
	executions.On("List").Return([]execmodel.ExecutionSnapshot{
		{ID: "1", Project: "alpha"},
		{ID: "2", Project: "gone"},
		{ID: "3", Project: "gone"},
		{ID: "4"},
		{ID: "5", Project: "also-gone"},
		{ID: "6", Project: "../projects"},
	}, "event")
	executions.On("RemoveProject", "gone", noThen).Return(nil).Once()
	executions.On("RemoveProject", "also-gone", noThen).Return(execservice.ErrProjectRunning).Once()
	core, logs := observer.New(zap.InfoLevel)
	s := newTestService(t, home, executions)
	s.logger = zap.New(core)

	// Act
	err := s.removeVanishedExecutions(t.Context())

	// Assert
	require.NoError(t, err, "a failure never stops the server's start")
	executions.AssertExpectations(t)
	executions.AssertNotCalled(t, "RemoveProject", "alpha", noThen)
	executions.AssertNotCalled(t, "RemoveProject", "../projects", noThen)
	var deleted []map[string]any
	for _, entry := range logs.FilterMessage("deleting the executions of a project whose folder vanished").All() {
		deleted = append(deleted, entry.ContextMap())
	}
	assert.Equal(t, []map[string]any{{"project": "also-gone", "executions": int64(1)}, {"project": "gone", "executions": int64(2)}}, deleted)
	assert.Equal(t, 1, logs.FilterMessage("the executions of a vanished project were kept").Len())
}

func TestProjectServiceKeepsTheExecutionsWhenTheProjectsFolderCannotBeRead(t *testing.T) {
	// Arrange
	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, "projects"), []byte("a file"), 0o600))
	executions := &execmock.MockBasedExecutionService{}
	s := newTestService(t, home, executions)

	// Act
	err := s.removeVanishedExecutions(t.Context())

	// Assert
	require.NoError(t, err)
	executions.AssertNotCalled(t, "List")
	executions.AssertNotCalled(t, "RemoveProject")
}
