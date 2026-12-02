package builtin

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
)

type MockBasedCleanableRepository struct {
	servicemock.MockBasedRepository
}

func (m *MockBasedCleanableRepository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return m.Called(ctx, opts).Error(0)
}
