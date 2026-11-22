package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
)

// MockBasedSource is the testify mock of integration.Source.
type MockBasedSource struct {
	mock.Mock
}

func (m *MockBasedSource) Definitions(ctx context.Context, types runtime.Types) ([]integration.Definition, error) {
	args := m.Called(ctx, types)
	definitions, _ := args.Get(0).([]integration.Definition)
	return definitions, args.Error(1)
}
