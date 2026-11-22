package integration

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// Cleaner is the cleanup half of builtin.Driver, which a test driver adds to its
// repository and engine.
type Cleaner interface {
	Cleanup(ctx context.Context) error
}

// MockBasedCleaner is the testify mock of Cleaner.
type MockBasedCleaner struct {
	mock.Mock
}

func (m *MockBasedCleaner) Cleanup(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
