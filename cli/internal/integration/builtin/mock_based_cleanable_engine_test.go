package builtin

import (
	"context"

	providermock "github.com/delfimarime/hecate/cli/internal/integration/provider/mock"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
)

// MockBasedCleanableEngine is the testify mock of cleanableEngine.
type MockBasedCleanableEngine struct {
	providermock.MockBasedEngine
}

func (m *MockBasedCleanableEngine) Cleanup(ctx context.Context, opts undo.Options) error {
	return m.Called(ctx, opts).Error(0)
}
