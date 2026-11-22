package builtin

import (
	"context"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

// MockBasedCleanableEngine is the testify mock of cleanableEngine.
type MockBasedCleanableEngine struct {
	servicemock.MockBasedEngine
}

func (m *MockBasedCleanableEngine) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return m.Called(ctx, opts).Error(0)
}
