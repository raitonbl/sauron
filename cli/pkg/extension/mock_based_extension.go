package extension

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedExtension is a testify mock of an Extension. Execute's response may be a
// function of the request.
type MockBasedExtension struct {
	mock.Mock
}

func (m *MockBasedExtension) Close() error {
	return m.Called().Error(0)
}

func (m *MockBasedExtension) Execute(ctx context.Context, req Request) (Response, error) {
	args := m.Called(ctx, req)
	if f, ok := args.Get(0).(func(Request) Response); ok {
		return f(req), args.Error(1)
	}
	resp, _ := args.Get(0).(Response)
	return resp, args.Error(1)
}

func (m *MockBasedExtension) Capabilities(ctx context.Context) ([]Expression, error) {
	args := m.Called(ctx)
	expressions, _ := args.Get(0).([]Expression)
	return expressions, args.Error(1)
}
