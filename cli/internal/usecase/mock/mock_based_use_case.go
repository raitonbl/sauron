package mock

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockBasedUseCase[R, O any] struct {
	mock.Mock
}

func (m *MockBasedUseCase[R, O]) Execute(ctx context.Context, req R) (O, error) {
	args := m.Called(ctx, req)
	out, _ := args.Get(0).(O)
	return out, args.Error(1)
}
