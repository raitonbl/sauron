package expect

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedSource is a testify mock of a Source with int64 IDs. Match may return a
// func(ref, name string) bool, called for every job, and Jobs a func() []Job, called
// on every read. Log writes the string it returns to w, or calls the func(io.Writer)
// error it returns.
type MockBasedSource struct {
	mock.Mock
}

func (m *MockBasedSource) Run(ctx context.Context, run int64) (Run, error) {
	args := m.Called(ctx, run)
	r, _ := args.Get(0).(Run)
	return r, args.Error(1)
}

func (m *MockBasedSource) Jobs(ctx context.Context, run int64, withStart bool) ([]Job, error) {
	args := m.Called(ctx, run, withStart)
	if f, ok := args.Get(0).(func() []Job); ok {
		return f(), args.Error(1)
	}
	jobs, _ := args.Get(0).([]Job)
	return jobs, args.Error(1)
}

func (m *MockBasedSource) Log(ctx context.Context, run int64, job Job, w io.Writer) error {
	args := m.Called(ctx, run, job, w)
	if f, ok := args.Get(0).(func(io.Writer) error); ok {
		return f(w)
	}
	if _, err := io.WriteString(w, args.String(0)); err != nil {
		return err
	}
	return args.Error(1)
}

func (m *MockBasedSource) Match(ref, name string) bool {
	args := m.Called(ref, name)
	if f, ok := args.Get(0).(func(string, string) bool); ok {
		return f(ref, name)
	}
	return args.Bool(0)
}

// MockBasedTriggerSource is a MockBasedSource that is also a JobTrigger.
type MockBasedTriggerSource struct {
	MockBasedSource
}

func (m *MockBasedTriggerSource) Trigger(ctx context.Context, run int64, jobs []Job, variables []service.Variable) error {
	return m.Called(ctx, run, jobs, variables).Error(0)
}
