package integration

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

// Cleaner is the cleanup half of builtin.Driver, which a test driver adds to its
// repository and engine.
type Cleaner interface {
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

// MockBasedCleaner is the testify mock of Cleaner.
type MockBasedCleaner struct {
	mock.Mock
}

func (m *MockBasedCleaner) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return m.Called(ctx, opts).Error(0)
}
