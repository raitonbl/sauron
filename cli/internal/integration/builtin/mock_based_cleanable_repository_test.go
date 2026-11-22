package builtin

import (
	"context"

	workflowmock "github.com/delfimarime/hecate/cli/internal/workflow/mock"
)

// MockBasedCleanableRepository is the testify mock of cleanableRepository.
type MockBasedCleanableRepository struct {
	workflowmock.MockBasedRepository
}

func (m *MockBasedCleanableRepository) Cleanup(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
