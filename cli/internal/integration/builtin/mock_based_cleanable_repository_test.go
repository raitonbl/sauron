package builtin

import (
	"context"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

// MockBasedCleanableRepository is the testify mock of cleanableRepository.
type MockBasedCleanableRepository struct {
	servicemock.MockBasedRepository
}

func (m *MockBasedCleanableRepository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return m.Called(ctx, opts).Error(0)
}
