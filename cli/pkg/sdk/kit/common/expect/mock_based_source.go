package expect

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedSource is a testify mock of Source. Match may return a
// func(ref, name string) bool, called for every job.
type MockBasedSource struct {
	mock.Mock
}

func (m *MockBasedSource) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedSource) Run(ctx context.Context) (Run, error) {
	args := m.Called(ctx)
	r, _ := args.Get(0).(Run)
	return r, args.Error(1)
}

func (m *MockBasedSource) Jobs(ctx context.Context, withStart bool) ([]Job, error) {
	args := m.Called(ctx, withStart)
	jobs, _ := args.Get(0).([]Job)
	return jobs, args.Error(1)
}

func (m *MockBasedSource) Log(ctx context.Context, job Job) (string, error) {
	args := m.Called(ctx, job)
	return args.String(0), args.Error(1)
}

func (m *MockBasedSource) Match(ref, name string) bool {
	args := m.Called(ref, name)
	if f, ok := args.Get(0).(func(string, string) bool); ok {
		return f(ref, name)
	}
	return args.Bool(0)
}
