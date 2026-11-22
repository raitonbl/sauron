package builtin

import (
	"context"

	providermock "github.com/delfimarime/hecate/cli/internal/integration/provider/mock"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
)

// MockBasedCleanableRepository is the testify mock of cleanableRepository.
type MockBasedCleanableRepository struct {
	providermock.MockBasedRepository
}

func (m *MockBasedCleanableRepository) Cleanup(ctx context.Context, opts undo.Options) error {
	return m.Called(ctx, opts).Error(0)
}
