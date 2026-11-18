// Package usecasetest holds the test doubles of the usecase contract. Only tests import
// it, so testify never reaches the binary; depguard enforces this.
package usecasetest

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedUseCase is the testify mock of usecase.UseCase, for the callers' tests.
type MockBasedUseCase[R, O any] struct {
	mock.Mock
}

// Execute returns what the expectation set with On("Execute", ...).Return(out, err).
func (m *MockBasedUseCase[R, O]) Execute(ctx context.Context, req R) (O, error) {
	args := m.Called(ctx, req)
	out, _ := args.Get(0).(O)
	return out, args.Error(1)
}
