package integration

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
)

// The package cannot import integration/mock, which imports it.
type MockBasedSource struct {
	mock.Mock
}

func (m *MockBasedSource) Definitions(ctx context.Context, types runtime.Types) ([]Definition, error) {
	args := m.Called(ctx, types)
	definitions, _ := args.Get(0).([]Definition)
	return definitions, args.Error(1)
}
