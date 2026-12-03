package expect

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// CurrentRun may return a func() (int64, error), called on every look.
type MockBasedRunLocator struct {
	mock.Mock
}

func (m *MockBasedRunLocator) RequireRun() error {
	return m.Called().Error(0)
}

func (m *MockBasedRunLocator) CurrentRun(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	if f, ok := args.Get(0).(func() (int64, error)); ok {
		return f()
	}
	id, _ := args.Get(0).(int64)
	return id, args.Error(1)
}
