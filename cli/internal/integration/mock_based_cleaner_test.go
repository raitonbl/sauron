package integration

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
)

// Cleaner is the cleanup half of builtin.Driver, which a test driver adds to its
// repository and engine.
type Cleaner interface {
	Cleanup(ctx context.Context, opts undo.Options) error
}

// MockBasedCleaner is the testify mock of Cleaner.
type MockBasedCleaner struct {
	mock.Mock
}

func (m *MockBasedCleaner) Cleanup(ctx context.Context, opts undo.Options) error {
	return m.Called(ctx, opts).Error(0)
}
