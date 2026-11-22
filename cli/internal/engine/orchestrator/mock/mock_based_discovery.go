package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

// MockBasedDiscovery is the testify mock of orchestrator.Discovery.
type MockBasedDiscovery struct {
	mock.Mock
}

// Discover returns what the expectation set with On("Discover", ctx, paths).Return(units, err).
func (m *MockBasedDiscovery) Discover(ctx context.Context, paths []string) ([]orchestrator.Unit, error) {
	args := m.Called(ctx, paths)
	units, _ := args.Get(0).([]orchestrator.Unit)
	return units, args.Error(1)
}
