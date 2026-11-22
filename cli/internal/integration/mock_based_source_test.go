package integration

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
)

// MockBasedSource is the testify mock of Source for this package's tests, which cannot
// import integration/mock: it imports this package.
type MockBasedSource struct {
	mock.Mock
}

func (m *MockBasedSource) Definitions(ctx context.Context, types runtime.Types) ([]Definition, error) {
	args := m.Called(ctx, types)
	definitions, _ := args.Get(0).([]Definition)
	return definitions, args.Error(1)
}
