package builtin

import (
	"context"

	workflowmock "github.com/delfimarime/hecate/cli/internal/workflow/mock"
)

// MockBasedCleanableEngine is the testify mock of cleanableEngine.
type MockBasedCleanableEngine struct {
	workflowmock.MockBasedEngine
}

func (m *MockBasedCleanableEngine) Cleanup(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
